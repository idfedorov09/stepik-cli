// Package auth реализует OAuth2 Authorization Code flow с локальным callback.
package auth

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/idfedorov09/stepik-cli/internal/config"
)

const (
	AuthorizeURL = "https://stepik.org/oauth2/authorize/"
	TokenURL     = "https://stepik.org/oauth2/token/"
)

// ErrNotLoggedIn — токена нет, нужно выполнить `stepik auth login`.
var ErrNotLoggedIn = errors.New("не выполнен вход: запустите `stepik auth login`")

// OAuth — клиент OAuth-приложения.
type OAuth struct {
	ClientID     string
	ClientSecret string
	HTTP         *http.Client
}

func (o OAuth) httpc() *http.Client {
	if o.HTTP != nil {
		return o.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// RedirectURI возвращает callback-адрес для заданного порта.
func RedirectURI(port int) string {
	return fmt.Sprintf("http://127.0.0.1:%d/callback", port)
}

func (o OAuth) AuthURL(redirect, state string) string {
	q := url.Values{}
	q.Set("client_id", o.ClientID)
	q.Set("redirect_uri", redirect)
	q.Set("response_type", "code")
	q.Set("state", state)
	return AuthorizeURL + "?" + q.Encode()
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func (o OAuth) token(ctx context.Context, form url.Values) (*config.Token, error) {
	if o.ClientSecret == "" {
		form.Set("client_id", o.ClientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if o.ClientSecret != "" {
		req.SetBasicAuth(o.ClientID, o.ClientSecret)
	}
	resp, err := o.httpc().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var tr tokenResp
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, fmt.Errorf("token endpoint: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if resp.StatusCode != 200 || tr.AccessToken == "" {
		return nil, fmt.Errorf("token endpoint: %s %s (HTTP %d)", tr.Error, tr.ErrorDesc, resp.StatusCode)
	}
	t := &config.Token{
		AccessToken:  tr.AccessToken,
		RefreshToken: tr.RefreshToken,
		TokenType:    tr.TokenType,
		Scope:        tr.Scope,
	}
	if tr.ExpiresIn > 0 {
		t.ExpiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	}
	return t, nil
}

func (o OAuth) Exchange(ctx context.Context, code, redirect string) (*config.Token, error) {
	return o.token(ctx, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirect},
	})
}

func (o OAuth) Refresh(ctx context.Context, refreshToken string) (*config.Token, error) {
	return o.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

func randomState() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func openBrowser(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	return cmd.Start()
}

// parseCallback достаёт code из вставленной пользователем ссылки (или голого кода).
func parseCallback(input, state string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", errors.New("пустой ввод")
	}
	if !strings.Contains(input, "code=") && !strings.Contains(input, "://") {
		return input, nil // голый код
	}
	u, err := url.Parse(input)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if e := q.Get("error"); e != "" {
		return "", fmt.Errorf("авторизация отклонена: %s %s", e, q.Get("error_description"))
	}
	if st := q.Get("state"); st != "" && st != state {
		return "", errors.New("несовпадение state: ссылка от другой попытки входа")
	}
	code := q.Get("code")
	if code == "" {
		return "", errors.New("в ссылке нет параметра code")
	}
	return code, nil
}

// Login выполняет браузерный вход (Authorization Code flow).
//
// Работает двумя способами одновременно:
//   - автоматически: локальный callback-сервер на 127.0.0.1:port (браузер на той же машине);
//   - вручную: пользователь вставляет в терминал адрес, на который его перебросило после
//     подтверждения (нужно, если CLI запущен на удалённой машине). manual=true отключает сервер.
//
// Если порт занят, остаётся ручной способ.
func Login(ctx context.Context, o OAuth, port int, open, manual bool, in io.Reader, out io.Writer) (*config.Token, error) {
	redirect := RedirectURI(port)
	state := randomState()

	type result struct {
		code string
		err  error
	}
	ch := make(chan result, 4)
	var once sync.Once
	send := func(r result) { once.Do(func() { ch <- r }) }

	listening := false
	if !manual {
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
			fmt.Fprintf(out, "(порт %d занят — автоматический callback недоступен, используйте ручной ввод ниже)\n", port)
		} else {
			listening = true
			mux := http.NewServeMux()
			mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if e := q.Get("error"); e != "" {
					fmt.Fprintf(w, "<h3>Ошибка авторизации: %s</h3>", html.EscapeString(e+" "+q.Get("error_description")))
					send(result{err: fmt.Errorf("авторизация отклонена: %s %s", e, q.Get("error_description"))})
					return
				}
				if q.Get("state") != state {
					http.Error(w, "state mismatch", http.StatusBadRequest)
					return
				}
				code := q.Get("code")
				if code == "" {
					http.Error(w, "no code", http.StatusBadRequest)
					return
				}
				fmt.Fprint(w, "<h3>stepik-cli: вход выполнен. Эту вкладку можно закрыть.</h3>")
				send(result{code: code})
			})
			srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
			go func() { _ = srv.Serve(ln) }()
			defer func() {
				sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = srv.Shutdown(sctx)
			}()
		}
	}

	authURL := o.AuthURL(redirect, state)
	fmt.Fprintf(out, "\nОткройте ссылку в браузере и подтвердите доступ:\n\n  %s\n\n", authURL)
	if listening {
		fmt.Fprintf(out, "Если браузер на этой же машине — всё произойдёт автоматически (callback %s).\n", redirect)
	}
	fmt.Fprintf(out, "Если CLI запущен на удалённой машине: после подтверждения браузер перейдёт на адрес\n"+
		"%s?code=... (страница не загрузится — это нормально).\nСкопируйте этот адрес целиком из адресной строки и вставьте сюда, затем Enter:\n> ", redirect)
	if open && !manual {
		if err := openBrowser(authURL); err != nil {
			fmt.Fprintf(os.Stderr, "(не удалось открыть браузер автоматически: %v)\n", err)
		}
	}

	if in != nil {
		go func() {
			sc := bufio.NewScanner(in)
			sc.Buffer(make([]byte, 64*1024), 1<<20)
			for sc.Scan() {
				code, err := parseCallback(sc.Text(), state)
				if err != nil {
					fmt.Fprintf(out, "%v. Попробуйте ещё раз:\n> ", err)
					continue
				}
				send(result{code: code})
				return
			}
		}()
	}

	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		return o.Exchange(ctx, r.code, redirect)
	case <-time.After(10 * time.Minute):
		return nil, errors.New("таймаут ожидания авторизации (10 минут)")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Session выдаёт актуальный access-токен, обновляя его при необходимости.
type Session struct {
	mu  sync.Mutex
	cfg *config.Config
	tok *config.Token
}

// LoadSession загружает сессию. STEPIK_TOKEN из окружения используется как есть.
func LoadSession() (*Session, error) {
	if v := os.Getenv("STEPIK_TOKEN"); v != "" {
		return &Session{tok: &config.Token{AccessToken: v}}, nil
	}
	tok, err := config.LoadToken()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotLoggedIn
		}
		return nil, err
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}
	return &Session{cfg: cfg, tok: tok}, nil
}

// Token возвращает access-токен; force=true принудительно обновляет его.
func (s *Session) Token(ctx context.Context, force bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && !s.tok.Expired() {
		return s.tok.AccessToken, nil
	}
	if s.cfg == nil || s.tok.RefreshToken == "" || s.cfg.ClientID == "" {
		if force || s.tok.Expired() {
			return "", errors.New("токен истёк и не может быть обновлён: выполните `stepik auth login`")
		}
		return s.tok.AccessToken, nil
	}
	nt, err := OAuth{ClientID: s.cfg.ClientID, ClientSecret: s.cfg.ClientSecret}.Refresh(ctx, s.tok.RefreshToken)
	if err != nil {
		return "", fmt.Errorf("не удалось обновить токен (%w); выполните `stepik auth login`", err)
	}
	if nt.RefreshToken == "" {
		nt.RefreshToken = s.tok.RefreshToken
	}
	s.tok = nt
	_ = config.SaveToken(nt)
	return nt.AccessToken, nil
}

// Info — сведения о текущем токене для `auth status`.
func (s *Session) Info() *config.Token { return s.tok }
