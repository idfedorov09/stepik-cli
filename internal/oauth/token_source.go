package oauth

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/idfedorov09/stepik-cli/internal/config"
)

// TokenSaver persists refreshed tokens.
type TokenSaver interface {
	SaveToken(*config.Token) error
}

// TokenSource returns valid access tokens, refreshing them when they expire.
// It is safe for concurrent use.
type TokenSource struct {
	client *Client // nil for static tokens
	saver  TokenSaver

	mu    sync.Mutex
	token *config.Token
}

// NewTokenSource returns a source that refreshes token through client and
// stores refreshed tokens with saver. A nil client yields a static source.
func NewTokenSource(client *Client, token *config.Token, saver TokenSaver) *TokenSource {
	return &TokenSource{client: client, token: token, saver: saver}
}

// StaticTokenSource returns a source that always yields accessToken.
func StaticTokenSource(accessToken string) *TokenSource {
	return &TokenSource{token: &config.Token{AccessToken: accessToken}}
}

// ErrTokenExpired is returned when a token has expired and cannot be refreshed.
var ErrTokenExpired = errors.New("токен истёк и не может быть обновлён: выполните `stepik auth login`")

// Token returns an access token. forceRefresh obtains a new one even if the
// cached token looks valid, e.g. after the API rejected it.
func (s *TokenSource) Token(ctx context.Context, forceRefresh bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !forceRefresh && !s.token.Expired() {
		return s.token.AccessToken, nil
	}
	if s.client == nil || s.client.ClientID == "" || s.token.RefreshToken == "" {
		return "", ErrTokenExpired
	}
	fresh, err := s.client.Refresh(ctx, s.token.RefreshToken)
	if err != nil {
		return "", fmt.Errorf("обновление токена: %w; выполните `stepik auth login`", err)
	}
	if fresh.RefreshToken == "" {
		fresh.RefreshToken = s.token.RefreshToken
	}
	s.token = fresh
	if s.saver != nil {
		if err := s.saver.SaveToken(fresh); err != nil {
			return "", fmt.Errorf("saving refreshed token: %w", err)
		}
	}
	return fresh.AccessToken, nil
}
