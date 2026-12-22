// Package config хранит настройки OAuth-приложения и токены пользователя.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const DefaultPort = 18787

// Config — параметры OAuth-приложения Stepik.
type Config struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret,omitempty"`
	Port         int    `json:"port,omitempty"`
}

// Token — OAuth2-токен пользователя.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Expired сообщает, что токен истёк (или истекает в ближайшую минуту).
func (t *Token) Expired() bool {
	return !t.ExpiresAt.IsZero() && time.Now().Add(time.Minute).After(t.ExpiresAt)
}

// Dir возвращает каталог конфигурации (STEPIK_CONFIG_DIR или ~/.config/stepik-cli).
func Dir() (string, error) {
	if d := os.Getenv("STEPIK_CONFIG_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "stepik-cli"), nil
}

func path(name string) (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, name), nil
}

func write(name string, v any) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func read(name string, v any) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// LoadConfig читает config.json. Если файла нет — возвращает пустой Config.
// Переменные окружения STEPIK_CLIENT_ID / STEPIK_CLIENT_SECRET имеют приоритет.
func LoadConfig() (*Config, error) {
	c := &Config{}
	if err := read("config.json", c); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if v := os.Getenv("STEPIK_CLIENT_ID"); v != "" {
		c.ClientID = v
	}
	if v := os.Getenv("STEPIK_CLIENT_SECRET"); v != "" {
		c.ClientSecret = v
	}
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	return c, nil
}

func SaveConfig(c *Config) error { return write("config.json", c) }

// LoadToken читает token.json. ErrNotExist, если пользователь не входил.
func LoadToken() (*Token, error) {
	t := &Token{}
	if err := read("token.json", t); err != nil {
		return nil, err
	}
	return t, nil
}

func SaveToken(t *Token) error { return write("token.json", t) }

// DeleteToken удаляет сохранённый токен.
func DeleteToken() error {
	p, err := path("token.json")
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
