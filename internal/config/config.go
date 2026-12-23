// Package config persists the OAuth application settings and user tokens.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// DefaultCallbackPort is the default port of the local OAuth callback server.
const DefaultCallbackPort = 18787

const (
	appFile   = "config.json"
	tokenFile = "token.json"
)

// App holds the settings of the Stepik OAuth application.
type App struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret,omitempty"`
	CallbackPort int    `json:"port,omitempty"`
}

// Token is an OAuth2 token of the user.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// expiryLeeway refreshes tokens slightly before they actually expire.
const expiryLeeway = time.Minute

// Expired reports whether the token has expired or is about to.
// Tokens without an expiry never expire.
func (t *Token) Expired() bool {
	return !t.ExpiresAt.IsZero() && time.Now().Add(expiryLeeway).After(t.ExpiresAt)
}

// Store reads and writes configuration files in a directory.
type Store struct {
	// Dir is the configuration directory.
	Dir string
}

// DefaultDir returns the per-user configuration directory
// (~/.config/stepik-cli on Linux).
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "stepik-cli"), nil
}

// LoadApp reads the application settings. A missing file yields defaults.
func (s *Store) LoadApp() (*App, error) {
	app := &App{}
	if err := s.read(appFile, app); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if app.CallbackPort == 0 {
		app.CallbackPort = DefaultCallbackPort
	}
	return app, nil
}

// SaveApp writes the application settings.
func (s *Store) SaveApp(app *App) error { return s.write(appFile, app) }

// LoadToken reads the user token. The error wraps fs.ErrNotExist if the user
// has not logged in.
func (s *Store) LoadToken() (*Token, error) {
	t := &Token{}
	if err := s.read(tokenFile, t); err != nil {
		return nil, err
	}
	return t, nil
}

// SaveToken writes the user token with owner-only permissions.
func (s *Store) SaveToken(t *Token) error { return s.write(tokenFile, t) }

// DeleteToken removes the stored token. A missing token is not an error.
func (s *Store) DeleteToken() error {
	if err := os.Remove(filepath.Join(s.Dir, tokenFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Store) read(name string, v any) error {
	path := filepath.Join(s.Dir, name)
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	return nil
}

func (s *Store) write(name string, v any) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Dir, name), b, 0o600)
}
