package cli

import (
	"bufio"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/auth"
	"github.com/idfedorov09/stepik-cli/internal/config"
)

func newAuthCmd() *cobra.Command {
	c := &cobra.Command{Use: "auth", Short: "Вход и выход (OAuth2 через браузер)"}
	c.AddCommand(newLoginCmd(), newLogoutCmd(), newAuthStatusCmd())
	return c
}

func prompt(r *bufio.Reader, label string) string {
	fmt.Fprint(os.Stderr, label)
	s, _ := r.ReadString('\n')
	return strings.TrimSpace(s)
}

func newLoginCmd() *cobra.Command {
	var clientID, secret string
	var port int
	var noOpen, manual bool
	c := &cobra.Command{
		Use:   "login",
		Short: "Войти через браузер (Authorization Code flow)",
		Long: `Войти в Stepik через браузер.

Перед первым входом создайте OAuth-приложение: https://stepik.org/oauth2/applications/
  - Client type:         public (секрет не нужен) или confidential
  - Authorization grant: authorization-code
  - Redirect uris:       http://127.0.0.1:18787/callback   (порт можно сменить флагом --port)

Затем:  stepik auth login --client-id ID --client-secret SECRET
Параметры сохраняются в ~/.config/stepik-cli/config.json, токен — в token.json (0600).
Дальше достаточно просто  stepik auth login.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadConfig()
			if err != nil {
				return err
			}
			if clientID != "" {
				cfg.ClientID = clientID
			}
			if secret != "" {
				cfg.ClientSecret = secret
			}
			if cmd.Flags().Changed("port") {
				cfg.Port = port
			}
			in := bufio.NewReader(os.Stdin)
			if cfg.ClientID == "" {
				fmt.Fprintf(os.Stderr, "Создайте приложение на https://stepik.org/oauth2/applications/ с redirect uri %s\n", auth.RedirectURI(cfg.Port))
				cfg.ClientID = prompt(in, "Client ID: ")
				cfg.ClientSecret = prompt(in, "Client Secret (пусто для public): ")
			}
			if cfg.ClientID == "" {
				return fmt.Errorf("client id не задан")
			}
			tok, err := auth.Login(cmd.Context(), auth.OAuth{ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret}, cfg.Port, !noOpen, manual, os.Stdin, os.Stderr)
			if err != nil {
				return err
			}
			if err := config.SaveConfig(cfg); err != nil {
				return err
			}
			if err := config.SaveToken(tok); err != nil {
				return err
			}
			app.client, app.authed = nil, false
			uid, err := app.UserID(cmd.Context())
			if err != nil {
				return fmt.Errorf("токен получен, но проверка не удалась: %w", err)
			}
			u, err := api.One[api.User](cmd.Context(), app.Client(), "users", uid)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Вход выполнен (user id %d)\n", uid)
				return nil
			}
			fmt.Fprintf(os.Stderr, "Вход выполнен: %s (id %d)\n", u.FullName, u.ID)
			return nil
		},
	}
	c.Flags().StringVar(&clientID, "client-id", "", "Client ID OAuth-приложения")
	c.Flags().StringVar(&secret, "client-secret", "", "Client Secret OAuth-приложения")
	c.Flags().IntVar(&port, "port", config.DefaultPort, "порт локального callback-сервера")
	c.Flags().BoolVar(&manual, "manual", false, "ручной режим: без локального сервера, вставить адрес после подтверждения (для удалённых машин)")
	c.Flags().BoolVar(&noOpen, "no-browser", false, "не открывать браузер автоматически, только вывести ссылку")
	return c
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Удалить сохранённый токен",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.DeleteToken(); err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "Токен удалён.")
			return nil
		},
	}
}

func newAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Показать состояние авторизации",
		RunE: func(cmd *cobra.Command, args []string) error {
			type status struct {
				LoggedIn  bool   `json:"logged_in"`
				UserID    int    `json:"user_id,omitempty"`
				Name      string `json:"name,omitempty"`
				ExpiresAt string `json:"expires_at,omitempty"`
				ConfigDir string `json:"config_dir"`
			}
			dir, _ := config.Dir()
			st := status{ConfigDir: dir}
			if err := app.NeedAuth(); err == nil {
				if uid, err := app.UserID(cmd.Context()); err == nil {
					st.LoggedIn, st.UserID = true, uid
					if u, err := api.One[api.User](cmd.Context(), app.Client(), "users", uid); err == nil {
						st.Name = u.FullName
					}
				}
				if t, err := config.LoadToken(); err == nil && !t.ExpiresAt.IsZero() {
					st.ExpiresAt = t.ExpiresAt.Format("2006-01-02 15:04:05")
				}
			}
			return app.emit(st, func(w io.Writer) {
				if !st.LoggedIn {
					fmt.Fprintln(w, "Не выполнен вход. Запустите: stepik auth login")
					return
				}
				fmt.Fprintf(w, "Вход выполнен: %s (id %d)\n", st.Name, st.UserID)
				if st.ExpiresAt != "" {
					fmt.Fprintf(w, "Токен действует до: %s (обновляется автоматически)\n", st.ExpiresAt)
				}
				fmt.Fprintf(w, "Конфиг: %s\n", st.ConfigDir)
			})
		},
	}
}

func newWhoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Кто я (id и имя текущего пользователя)",
		RunE: func(cmd *cobra.Command, args []string) error {
			uid, err := app.UserID(cmd.Context())
			if err != nil {
				return err
			}
			u, err := api.One[api.User](cmd.Context(), app.Client(), "users", uid)
			if err != nil {
				return err
			}
			return app.emit(map[string]any{"id": u.ID, "name": u.FullName, "alias": u.Alias, "url": "https://stepik.org/users/" + url.PathEscape(fmt.Sprint(u.ID))},
				func(w io.Writer) { fmt.Fprintf(w, "%s (id %d)\n", u.FullName, u.ID) })
		},
	}
}
