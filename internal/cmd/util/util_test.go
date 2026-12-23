package util

import (
	"context"
	"errors"
	"testing"

	"github.com/idfedorov09/stepik-cli/internal/config"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/spf13/cobra"
)

func TestFactoryWithoutToken(t *testing.T) {
	t.Setenv(EnvToken, "")
	f := NewFactory(&ConfigFlags{ConfigDir: t.TempDir()})
	c, err := f.Client()
	if err != nil {
		t.Fatalf("Client() error = %v", err)
	}
	if c.Authenticated() {
		t.Error("Client() is authenticated without a stored token")
	}
	if _, err := f.AuthenticatedClient(); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("AuthenticatedClient() error = %v, want ErrNotLoggedIn", err)
	}
	if _, err := f.CurrentUserID(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("CurrentUserID() error = %v, want ErrNotLoggedIn", err)
	}
}

func TestFactoryWithStoredToken(t *testing.T) {
	t.Setenv(EnvToken, "")
	dir := t.TempDir()
	if err := (&config.Store{Dir: dir}).SaveToken(&config.Token{AccessToken: "a"}); err != nil {
		t.Fatal(err)
	}
	f := NewFactory(&ConfigFlags{ConfigDir: dir})
	c, err := f.AuthenticatedClient()
	if err != nil {
		t.Fatalf("AuthenticatedClient() error = %v", err)
	}
	if !c.Authenticated() {
		t.Error("client is not authenticated")
	}
}

func TestFactoryEnvOverrides(t *testing.T) {
	t.Setenv(EnvToken, "env-token")
	t.Setenv(EnvClientID, "env-id")
	f := NewFactory(&ConfigFlags{ConfigDir: t.TempDir()})
	c, err := f.Client()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Authenticated() {
		t.Errorf("%s did not authenticate the client", EnvToken)
	}
	app, err := f.LoadApp()
	if err != nil {
		t.Fatal(err)
	}
	if app.ClientID != "env-id" {
		t.Errorf("ClientID = %q, want env-id", app.ClientID)
	}
}

func TestCheckErr(t *testing.T) {
	var gotMsg string
	var gotCode int
	BehaviorOnFatal(func(msg string, code int) { gotMsg, gotCode = msg, code })
	defer DefaultBehaviorOnFatal()

	CheckErr(nil)
	if gotCode != 0 {
		t.Fatalf("CheckErr(nil) called fatal handler")
	}

	cmd := &cobra.Command{Use: "stepik"}
	CheckErr(UsageErrorf(cmd, "плохой аргумент %d", 1))
	if want := "ошибка: плохой аргумент 1\nСм. справку: 'stepik --help'"; gotMsg != want || gotCode != DefaultErrorExitCode {
		t.Errorf("CheckErr(usage) = %q, %d; want %q, %d", gotMsg, gotCode, want, DefaultErrorExitCode)
	}

	CheckErr(&stepik.APIError{StatusCode: 404, Path: "/api/x", Body: "nope"})
	if want := "ошибка: stepik API /api/x: HTTP 404: nope"; gotMsg != want {
		t.Errorf("CheckErr(api) = %q, want %q", gotMsg, want)
	}
}
