package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/idfedorov09/stepik-cli/internal/config"
)

func TestParseRedirect(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "redirect url", input: "http://127.0.0.1:18787/callback?code=abc&state=s1", want: "abc"},
		{name: "bare code", input: "  rawcode \n", want: "rawcode"},
		{name: "state mismatch", input: "http://127.0.0.1:18787/callback?code=abc&state=zzz", wantErr: true},
		{name: "denied", input: "http://127.0.0.1/callback?error=access_denied", wantErr: true},
		{name: "no code", input: "http://127.0.0.1/callback?state=s1", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseRedirect(tt.input, "s1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseRedirect() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseRedirect() = %q, want %q", got, tt.want)
			}
		})
	}
}

type memSaver struct{ saved *config.Token }

func (m *memSaver) SaveToken(t *config.Token) error { m.saved = t; return nil }

func TestTokenSourceRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if got := r.PostForm.Get("grant_type"); got != "refresh_token" {
			t.Errorf("grant_type = %q, want refresh_token", got)
		}
		if got := r.PostForm.Get("client_id"); got != "public-id" {
			t.Errorf("client_id = %q, want public-id (public client)", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "new", "expires_in": 3600})
	}))
	defer srv.Close()

	saver := &memSaver{}
	client := &Client{ClientID: "public-id", TokenURL: srv.URL}
	ts := NewTokenSource(client, &config.Token{AccessToken: "old", RefreshToken: "r1"}, saver)

	got, err := ts.Token(context.Background(), true)
	if err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	if got != "new" {
		t.Errorf("Token() = %q, want new", got)
	}
	if saver.saved == nil || saver.saved.RefreshToken != "r1" {
		t.Errorf("saved token = %+v, want refresh token r1 preserved", saver.saved)
	}
}

func TestStaticTokenSourceCannotRefresh(t *testing.T) {
	ts := StaticTokenSource("tok")
	if got, err := ts.Token(context.Background(), false); err != nil || got != "tok" {
		t.Errorf("Token(false) = %q, %v; want tok, nil", got, err)
	}
	if _, err := ts.Token(context.Background(), true); err == nil {
		t.Error("Token(true) error = nil, want ErrTokenExpired")
	}
}
