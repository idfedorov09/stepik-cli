// Package oauth implements the OAuth2 authorization code flow against Stepik
// and a refreshing token source for API requests.
package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/idfedorov09/stepik-cli/internal/config"
)

// Stepik OAuth2 endpoints.
const (
	AuthorizeURL = "https://stepik.org/oauth2/authorize/"
	TokenURL     = "https://stepik.org/oauth2/token/"
)

// Client is a registered Stepik OAuth application.
type Client struct {
	ClientID string
	// ClientSecret is empty for public clients.
	ClientSecret string
	// HTTPClient is used for token requests; nil means a client with a timeout.
	HTTPClient *http.Client
	// TokenURL overrides the token endpoint, e.g. for tests.
	TokenURL string
}

// RedirectURI returns the loopback callback address for port.
func RedirectURI(port int) string { return fmt.Sprintf("http://127.0.0.1:%d/callback", port) }

// AuthCodeURL returns the URL of the consent page.
func (c *Client) AuthCodeURL(redirectURI, state string) string {
	q := url.Values{
		"client_id":     {c.ClientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"state":         {state},
	}
	return AuthorizeURL + "?" + q.Encode()
}

// Exchange trades an authorization code for a token.
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (*config.Token, error) {
	return c.token(ctx, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	})
}

// Refresh obtains a new token using a refresh token.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (*config.Token, error) {
	return c.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
	ExpiresIn        int64  `json:"expires_in"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (c *Client) token(ctx context.Context, form url.Values) (*config.Token, error) {
	if c.ClientSecret == "" {
		form.Set("client_id", c.ClientID)
	}
	endpoint := c.TokenURL
	if endpoint == "" {
		endpoint = TokenURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.ClientSecret != "" {
		req.SetBasicAuth(c.ClientID, c.ClientSecret)
	}
	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, fmt.Errorf("token endpoint: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		return nil, fmt.Errorf("token endpoint: HTTP %d: %s %s", resp.StatusCode, tr.Error, tr.ErrorDescription)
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
