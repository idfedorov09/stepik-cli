package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/config"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/oauth"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

func setup(t *testing.T, stepicsUser int) *cmdtesting.TestFactory {
	t.Helper()
	f := cmdtesting.NewTestFactory(t)
	f.UserID = 7
	f.Handle("/api/stepics/1", cmdtesting.Envelope("stepics", map[string]any{"id": 1, "user": stepicsUser}))
	f.Handle("/api/users/7", cmdtesting.Envelope("users", map[string]any{"id": 7, "full_name": "Иван Петров"}))
	return f
}

// loginResult records what the fake OAuth flow received.
type loginResult struct {
	ClientID     string
	ClientSecret string
	Port         int
	Manual       bool
	OpenBrowser  bool
}

func newLogin(t *testing.T, f *cmdtesting.TestFactory, in string, flags ...string) (*LoginOptions, *cobra.Command, *loginResult, *bytes.Buffer) {
	t.Helper()
	streams, inBuf, _, errOut := iostreams.NewTest()
	inBuf.WriteString(in)
	o := NewLoginOptions(streams)
	got := &loginResult{}
	o.login = func(_ context.Context, c *oauth.Client, opts oauth.LoginOptions) (*config.Token, error) {
		*got = loginResult{c.ClientID, c.ClientSecret, opts.CallbackPort, opts.Manual, opts.OpenBrowser}
		return &config.Token{AccessToken: "fresh"}, nil
	}
	o.newClient = func(string) *stepik.Client {
		return stepik.NewClient(stepik.WithBaseURL(f.URL()), stepik.WithTokenSource(oauth.StaticTokenSource("fresh")))
	}
	cmd := &cobra.Command{}
	o.AddFlags(cmd)
	if err := cmd.ParseFlags(flags); err != nil {
		t.Fatal(err)
	}
	return o, cmd, got, errOut
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name      string
		saved     *config.App
		in        string
		flags     []string
		wantLogin loginResult
		wantApp   config.App
	}{
		{
			name:      "flags",
			flags:     []string{"--client-id", "id", "--client-secret", "secret", "--port", "9000", "--no-browser"},
			wantLogin: loginResult{ClientID: "id", ClientSecret: "secret", Port: 9000},
			wantApp:   config.App{ClientID: "id", ClientSecret: "secret", CallbackPort: 9000},
		},
		{
			name:      "saved",
			saved:     &config.App{ClientID: "saved", CallbackPort: 9100},
			flags:     []string{"--manual"},
			wantLogin: loginResult{ClientID: "saved", Port: 9100, Manual: true, OpenBrowser: true},
			wantApp:   config.App{ClientID: "saved", CallbackPort: 9100},
		},
		{
			name:      "prompt",
			in:        "typed\ntyped-secret\n",
			wantLogin: loginResult{ClientID: "typed", ClientSecret: "typed-secret", Port: config.DefaultCallbackPort, OpenBrowser: true},
			wantApp:   config.App{ClientID: "typed", ClientSecret: "typed-secret", CallbackPort: config.DefaultCallbackPort},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, 7)
			if tt.saved != nil {
				if err := f.Store.SaveApp(tt.saved); err != nil {
					t.Fatal(err)
				}
			}
			o, cmd, got, errOut := newLogin(t, f, tt.in, tt.flags...)
			if err := o.Complete(f, cmd); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if err := o.Validate(); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if err := o.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if diff := cmp.Diff(tt.wantLogin, *got); diff != "" {
				t.Errorf("login options mismatch (-want +got):\n%s", diff)
			}
			app, err := f.Store.LoadApp()
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.wantApp, *app); diff != "" {
				t.Errorf("saved app mismatch (-want +got):\n%s", diff)
			}
			tok, err := f.Store.LoadToken()
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff("fresh", tok.AccessToken); diff != "" {
				t.Errorf("saved token mismatch (-want +got):\n%s", diff)
			}
			if want := "Вход выполнен: Иван Петров (id 7)"; !strings.Contains(errOut.String(), want) {
				t.Errorf("stderr missing %q:\n%s", want, errOut)
			}
		})
	}
}

func TestLoginNoClientID(t *testing.T) {
	f := setup(t, 7)
	o, cmd, _, _ := newLogin(t, f, "\n\n")
	if err := o.Complete(f, cmd); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Validate(); err == nil {
		t.Fatal("Validate() succeeded without client id, want error")
	}
}

func TestLoginVerificationFails(t *testing.T) {
	f := setup(t, 0)
	o, cmd, _, _ := newLogin(t, f, "", "--client-id", "id")
	if err := o.Complete(f, cmd); err != nil {
		t.Fatal(err)
	}
	err := o.Run(context.Background())
	if !errors.Is(err, stepik.ErrGuest) {
		t.Fatalf("Run() error = %v, want %v", err, stepik.ErrGuest)
	}
}

func TestLogout(t *testing.T) {
	f := setup(t, 7)
	if err := f.Store.SaveToken(&config.Token{AccessToken: "x"}); err != nil {
		t.Fatal(err)
	}
	streams, _, _, errOut := iostreams.NewTest()
	o := NewLogoutOptions(streams)
	for i := range 2 { // a second logout without a token is not an error
		if err := o.Complete(f); err != nil {
			t.Fatal(err)
		}
		if err := o.Run(); err != nil {
			t.Fatalf("Run() #%d error = %v", i+1, err)
		}
	}
	if _, err := f.Store.LoadToken(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("LoadToken() error = %v, want fs.ErrNotExist", err)
	}
	if want := "Токен удалён.\n"; !strings.HasPrefix(errOut.String(), want) {
		t.Errorf("stderr = %q, want prefix %q", errOut, want)
	}
}

func runStatus(t *testing.T, f *cmdtesting.TestFactory, format string) string {
	t.Helper()
	streams, _, out, _ := iostreams.NewTest()
	o := NewStatusOptions(streams)
	o.PrintFlags.OutputFormat = format
	if err := o.Complete(f); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return out.String()
}

func TestStatusJSON(t *testing.T) {
	expires := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name   string
		userID int
		want   Status
	}{
		{
			name:   "logged in",
			userID: 7,
			want:   Status{LoggedIn: true, UserID: 7, Name: "Иван Петров", ExpiresAt: "2027-01-02 03:04:05"},
		},
		{name: "logged out", userID: 0, want: Status{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, 7)
			f.UserID = tt.userID
			if err := f.Store.SaveToken(&config.Token{AccessToken: "x", ExpiresAt: expires}); err != nil {
				t.Fatal(err)
			}
			out := runStatus(t, f, "json")
			var got Status
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("decoding output: %v\n%s", err, out)
			}
			tt.want.ConfigDir = f.Store.Dir
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("status mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestStatusHuman(t *testing.T) {
	tests := []struct {
		name   string
		userID int
		want   []string
	}{
		{name: "logged in", userID: 7, want: []string{"Вход выполнен: Иван Петров (id 7)", "Конфиг: "}},
		{name: "logged out", userID: 0, want: []string{"Не выполнен вход. Запустите: stepik auth login"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, 7)
			f.UserID = tt.userID
			out := runStatus(t, f, "")
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestNewCmdAuth(t *testing.T) {
	cmd := NewCmdAuth(setup(t, 7), iostreams.IOStreams{})
	var got []string
	for _, c := range cmd.Commands() {
		got = append(got, c.Name())
	}
	if diff := cmp.Diff([]string{"login", "logout", "status"}, got); diff != "" {
		t.Errorf("subcommands mismatch (-want +got):\n%s", diff)
	}
}
