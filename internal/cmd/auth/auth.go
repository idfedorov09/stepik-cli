// Package auth implements the 'stepik auth' command and its subcommands
// login, logout and status.
package auth

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/config"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/oauth"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

// applicationsURL is where users register their OAuth application.
const applicationsURL = "https://stepik.org/oauth2/applications/"

// expiresLayout formats the token expiry in 'stepik auth status'.
const expiresLayout = "2006-01-02 15:04:05"

var (
	authLong = templates.LongDesc(`
		Вход в Stepik через браузер (OAuth2 Authorization Code flow), выход и
		проверка состояния авторизации.`)

	loginLong = templates.LongDesc(`
		Войти в Stepik через браузер.

		Перед первым входом создайте OAuth-приложение: https://stepik.org/oauth2/applications/
		  - Client type:         public (секрет не нужен) или confidential
		  - Authorization grant: authorization-code
		  - Redirect uris:       http://127.0.0.1:18787/callback   (порт можно сменить флагом --port)

		Затем:  stepik auth login --client-id ID --client-secret SECRET
		Параметры сохраняются в ~/.config/stepik-cli/config.json, токен — в token.json (0600).
		Дальше достаточно просто  stepik auth login.`)

	loginExample = templates.Examples(`
		# Первый вход
		stepik auth login --client-id ID --client-secret SECRET

		# Повторный вход с сохранёнными параметрами
		stepik auth login

		# Вход на удалённой машине: вставить адрес после подтверждения
		stepik auth login --manual`)

	statusExample = templates.Examples(`
		# Состояние авторизации
		stepik auth status

		# В JSON
		stepik auth status -o json`)
)

// NewCmdAuth returns the 'auth' command with its subcommands.
func NewCmdAuth(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Вход и выход (OAuth2 через браузер)",
		Long:  authLong,
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(NewCmdLogin(f, streams), NewCmdLogout(f, streams), NewCmdStatus(f, streams))
	return cmd
}

// LoginOptions holds the parameters of 'stepik auth login'.
type LoginOptions struct {
	ClientID     string
	ClientSecret string
	CallbackPort int
	Manual       bool
	NoBrowser    bool

	store *config.Store
	app   *config.App
	// in buffers o.In; it is shared by the prompts and the OAuth flow so that
	// no buffered input is lost between them.
	in *bufio.Reader
	// login runs the OAuth flow; tests replace it.
	login func(ctx context.Context, c *oauth.Client, opts oauth.LoginOptions) (*config.Token, error)
	// newClient returns an API client authenticated with accessToken.
	newClient func(accessToken string) *stepik.Client

	iostreams.IOStreams
}

// NewLoginOptions returns LoginOptions with defaults.
func NewLoginOptions(streams iostreams.IOStreams) *LoginOptions {
	return &LoginOptions{
		CallbackPort: config.DefaultCallbackPort,
		login: func(ctx context.Context, c *oauth.Client, opts oauth.LoginOptions) (*config.Token, error) {
			return c.Login(ctx, opts)
		},
		newClient: func(accessToken string) *stepik.Client {
			return stepik.NewClient(stepik.WithTokenSource(oauth.StaticTokenSource(accessToken)))
		},
		IOStreams: streams,
	}
}

// NewCmdLogin returns the 'auth login' command.
func NewCmdLogin(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewLoginOptions(streams)
	cmd := &cobra.Command{
		Use:     "login",
		Short:   "Войти через браузер (Authorization Code flow)",
		Long:    loginLong,
		Example: loginExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, cmd))
			cmdutil.CheckErr(o.Validate())
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.AddFlags(cmd)
	return cmd
}

// AddFlags registers the flags of 'auth login' on cmd.
func (o *LoginOptions) AddFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.ClientID, "client-id", o.ClientID, "Client ID OAuth-приложения")
	cmd.Flags().StringVar(&o.ClientSecret, "client-secret", o.ClientSecret, "Client Secret OAuth-приложения")
	cmd.Flags().IntVar(&o.CallbackPort, "port", o.CallbackPort, "порт локального callback-сервера")
	cmd.Flags().BoolVar(&o.Manual, "manual", o.Manual, "ручной режим: без локального сервера, вставить адрес после подтверждения (для удалённых машин)")
	cmd.Flags().BoolVar(&o.NoBrowser, "no-browser", o.NoBrowser, "не открывать браузер автоматически, только вывести ссылку")
}

// Complete merges the saved application settings with the flags and asks
// for the client credentials if they are still unknown.
func (o *LoginOptions) Complete(f cmdutil.Factory, cmd *cobra.Command) error {
	var err error
	if o.store, err = f.ConfigStore(); err != nil {
		return err
	}
	if o.app, err = f.LoadApp(); err != nil {
		return err
	}
	if o.ClientID != "" {
		o.app.ClientID = o.ClientID
	}
	if o.ClientSecret != "" {
		o.app.ClientSecret = o.ClientSecret
	}
	if cmd.Flags().Changed("port") {
		o.app.CallbackPort = o.CallbackPort
	}
	in := o.In
	if in == nil {
		in = strings.NewReader("")
	}
	o.in = bufio.NewReader(in)
	if o.app.ClientID == "" {
		fmt.Fprintf(o.ErrOut, "Создайте приложение на %s с redirect uri %s\n", applicationsURL, oauth.RedirectURI(o.app.CallbackPort))
		o.app.ClientID = prompt(o.in, o.ErrOut, "Client ID: ")
		o.app.ClientSecret = prompt(o.in, o.ErrOut, "Client Secret (пусто для public): ")
	}
	return nil
}

// Validate checks that the options are consistent.
func (o *LoginOptions) Validate() error {
	if o.app.ClientID == "" {
		return errors.New("client id не задан")
	}
	return nil
}

// Run performs the login, saves the settings and the token and verifies the
// token against the API.
func (o *LoginOptions) Run(ctx context.Context) error {
	oc := &oauth.Client{ClientID: o.app.ClientID, ClientSecret: o.app.ClientSecret}
	tok, err := o.login(ctx, oc, oauth.LoginOptions{
		CallbackPort: o.app.CallbackPort,
		Manual:       o.Manual,
		OpenBrowser:  !o.NoBrowser,
		In:           o.in,
		Out:          o.ErrOut,
	})
	if err != nil {
		return err
	}
	if err := o.store.SaveApp(o.app); err != nil {
		return err
	}
	if err := o.store.SaveToken(tok); err != nil {
		return err
	}
	return o.verify(ctx, tok.AccessToken)
}

// verify checks the fresh token and greets the user.
func (o *LoginOptions) verify(ctx context.Context, accessToken string) error {
	c := o.newClient(accessToken)
	uid, err := stepik.CurrentUserID(ctx, c)
	if err != nil {
		return fmt.Errorf("токен получен, но проверка не удалась: %w", err)
	}
	u, err := stepik.Get[stepik.User](ctx, c, uid)
	if err != nil {
		fmt.Fprintf(o.ErrOut, "Вход выполнен (user id %d)\n", uid)
		return nil
	}
	fmt.Fprintf(o.ErrOut, "Вход выполнен: %s (id %d)\n", u.FullName, u.ID)
	return nil
}

// prompt prints label to w and returns the next trimmed line read from r.
func prompt(r *bufio.Reader, w io.Writer, label string) string {
	fmt.Fprint(w, label)
	s, _ := r.ReadString('\n')
	return strings.TrimSpace(s)
}

// LogoutOptions holds the parameters of 'stepik auth logout'.
type LogoutOptions struct {
	store *config.Store

	iostreams.IOStreams
}

// NewLogoutOptions returns LogoutOptions with defaults.
func NewLogoutOptions(streams iostreams.IOStreams) *LogoutOptions {
	return &LogoutOptions{IOStreams: streams}
}

// NewCmdLogout returns the 'auth logout' command.
func NewCmdLogout(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewLogoutOptions(streams)
	return &cobra.Command{
		Use:   "logout",
		Short: "Удалить сохранённый токен",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Run())
		},
	}
}

// Complete fills in fields derived from the factory.
func (o *LogoutOptions) Complete(f cmdutil.Factory) error {
	var err error
	o.store, err = f.ConfigStore()
	return err
}

// Run deletes the saved token.
func (o *LogoutOptions) Run() error {
	if err := o.store.DeleteToken(); err != nil {
		return err
	}
	fmt.Fprintln(o.ErrOut, "Токен удалён.")
	return nil
}

// Status is the authorization state printed by 'stepik auth status'.
type Status struct {
	LoggedIn  bool   `json:"logged_in"`
	UserID    int    `json:"user_id,omitempty"`
	Name      string `json:"name,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	ConfigDir string `json:"config_dir"`
}

// StatusOptions holds the parameters of 'stepik auth status'.
type StatusOptions struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	store      *config.Store
	client     *stepik.Client
	userID     func(ctx context.Context) (int, error)

	iostreams.IOStreams
}

// NewStatusOptions returns StatusOptions with defaults.
func NewStatusOptions(streams iostreams.IOStreams) *StatusOptions {
	return &StatusOptions{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdStatus returns the 'auth status' command.
func NewCmdStatus(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewStatusOptions(streams)
	cmd := &cobra.Command{
		Use:     "status",
		Short:   "Показать состояние авторизации",
		Example: statusExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory and flags.
func (o *StatusOptions) Complete(f cmdutil.Factory) error {
	var err error
	if o.store, err = f.ConfigStore(); err != nil {
		return err
	}
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.userID = f.CurrentUserID
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printStatus))
	return err
}

// Run prints the authorization state. Failing checks mean "not logged in"
// rather than an error.
func (o *StatusOptions) Run(ctx context.Context) error {
	st := Status{ConfigDir: o.store.Dir}
	if o.client.Authenticated() {
		if uid, err := o.userID(ctx); err == nil {
			st.LoggedIn, st.UserID = true, uid
			if u, err := stepik.Get[stepik.User](ctx, o.client, uid); err == nil {
				st.Name = u.FullName
			}
		}
		if t, err := o.store.LoadToken(); err == nil && !t.ExpiresAt.IsZero() {
			st.ExpiresAt = t.ExpiresAt.Format(expiresLayout)
		}
	}
	return o.printer.PrintObj(st, o.Out)
}

func printStatus(st Status, w io.Writer) error {
	if !st.LoggedIn {
		_, err := fmt.Fprintln(w, "Не выполнен вход. Запустите: stepik auth login")
		return err
	}
	fmt.Fprintf(w, "Вход выполнен: %s (id %d)\n", st.Name, st.UserID)
	if st.ExpiresAt != "" {
		fmt.Fprintf(w, "Токен действует до: %s (обновляется автоматически)\n", st.ExpiresAt)
	}
	_, err := fmt.Fprintf(w, "Конфиг: %s\n", st.ConfigDir)
	return err
}
