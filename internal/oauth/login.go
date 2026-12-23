package oauth

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/idfedorov09/stepik-cli/internal/config"
)

const (
	loginTimeout    = 10 * time.Minute
	shutdownTimeout = 2 * time.Second
)

// LoginOptions configure the interactive login flow.
type LoginOptions struct {
	// CallbackPort is the loopback port registered as the redirect URI.
	CallbackPort int
	// Manual disables the local callback server; the user pastes the redirect
	// URL into In instead. It is required when the CLI runs on a remote host.
	Manual bool
	// OpenBrowser opens the consent page in the default browser.
	OpenBrowser bool
	// In is read for a pasted redirect URL; nil disables manual input.
	In io.Reader
	// Out receives instructions for the user.
	Out io.Writer
}

// Login runs the authorization code flow and returns the issued token.
//
// The code is accepted from whichever source delivers it first: the loopback
// callback server (browser on the same machine) or a redirect URL pasted into
// opts.In (browser on another machine). If the callback port is busy, only
// manual input remains.
func (c *Client) Login(ctx context.Context, opts LoginOptions) (*config.Token, error) {
	redirectURI := RedirectURI(opts.CallbackPort)
	state, err := randomState()
	if err != nil {
		return nil, err
	}

	codes := make(chan codeResult, 1)
	var once sync.Once
	deliver := func(r codeResult) { once.Do(func() { codes <- r }) }

	listening := false
	if !opts.Manual {
		stop, err := serveCallback(opts.CallbackPort, state, deliver)
		if err != nil {
			fmt.Fprintf(opts.Out, "(порт %d занят — автоматический callback недоступен, используйте ручной ввод ниже)\n", opts.CallbackPort)
		} else {
			listening = true
			defer stop()
		}
	}

	authURL := c.AuthCodeURL(redirectURI, state)
	fmt.Fprintf(opts.Out, "\nОткройте ссылку в браузере и подтвердите доступ:\n\n  %s\n\n", authURL)
	if listening {
		fmt.Fprintf(opts.Out, "Если браузер на этой же машине — всё произойдёт автоматически (callback %s).\n", redirectURI)
	}
	if opts.In != nil {
		fmt.Fprintf(opts.Out, "Если CLI запущен на удалённой машине: после подтверждения браузер перейдёт на адрес\n"+
			"%s?code=... (страница не загрузится — это нормально).\n"+
			"Скопируйте этот адрес целиком из адресной строки и вставьте сюда, затем Enter:\n> ", redirectURI)
		go readPastedCode(opts.In, opts.Out, state, deliver)
	}
	if opts.OpenBrowser && listening {
		if err := openBrowser(authURL); err != nil {
			fmt.Fprintf(opts.Out, "(браузер не открылся автоматически: %v)\n", err)
		}
	}

	timer := time.NewTimer(loginTimeout)
	defer timer.Stop()
	select {
	case r := <-codes:
		if r.err != nil {
			return nil, r.err
		}
		return c.Exchange(ctx, r.code, redirectURI)
	case <-timer.C:
		return nil, fmt.Errorf("истекло время ожидания авторизации (%v)", loginTimeout)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type codeResult struct {
	code string
	err  error
}

// serveCallback starts the loopback callback server and returns a function
// that shuts it down.
func serveCallback(port int, state string, deliver func(codeResult)) (stop func(), err error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if e := q.Get("error"); e != "" {
			fmt.Fprintf(w, "<h3>Ошибка авторизации: %s</h3>", html.EscapeString(e+" "+q.Get("error_description")))
			deliver(codeResult{err: fmt.Errorf("авторизация отклонена: %s %s", e, q.Get("error_description"))})
			return
		}
		if q.Get("state") != state {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, "<h3>stepik-cli: вход выполнен. Эту вкладку можно закрыть.</h3>")
		deliver(codeResult{code: code})
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}, nil
}

func readPastedCode(in io.Reader, out io.Writer, state string, deliver func(codeResult)) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		code, err := ParseRedirect(sc.Text(), state)
		if err != nil {
			fmt.Fprintf(out, "%v. Попробуйте ещё раз:\n> ", err)
			continue
		}
		deliver(codeResult{code: code})
		return
	}
}

// ParseRedirect extracts the authorization code from a pasted redirect URL.
// A bare code is accepted as is. A state that does not match is rejected.
func ParseRedirect(input, state string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", errors.New("пустой ввод")
	}
	if !strings.Contains(input, "code=") && !strings.Contains(input, "://") {
		return input, nil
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

func randomState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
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
