package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestStoreRoundTrip(t *testing.T) {
	s := &Store{Dir: filepath.Join(t.TempDir(), "nested")}

	app, err := s.LoadApp()
	if err != nil {
		t.Fatalf("LoadApp() on empty dir error = %v", err)
	}
	if app.CallbackPort != DefaultCallbackPort {
		t.Errorf("default CallbackPort = %d, want %d", app.CallbackPort, DefaultCallbackPort)
	}
	if _, err := s.LoadToken(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("LoadToken() on empty dir error = %v, want fs.ErrNotExist", err)
	}

	want := &Token{AccessToken: "a", RefreshToken: "r", ExpiresAt: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	if err := s.SaveToken(want); err != nil {
		t.Fatalf("SaveToken() error = %v", err)
	}
	info, err := os.Stat(filepath.Join(s.Dir, tokenFile))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("token file permissions = %o, want 600", perm)
	}
	got, err := s.LoadToken()
	if err != nil {
		t.Fatalf("LoadToken() error = %v", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("token mismatch (-want +got):\n%s", diff)
	}

	if err := s.DeleteToken(); err != nil {
		t.Fatalf("DeleteToken() error = %v", err)
	}
	if err := s.DeleteToken(); err != nil {
		t.Errorf("second DeleteToken() error = %v, want nil", err)
	}
}

func TestTokenExpired(t *testing.T) {
	tests := []struct {
		name string
		tok  Token
		want bool
	}{
		{name: "no expiry", tok: Token{}, want: false},
		{name: "future", tok: Token{ExpiresAt: time.Now().Add(time.Hour)}, want: false},
		{name: "within leeway", tok: Token{ExpiresAt: time.Now().Add(30 * time.Second)}, want: true},
		{name: "past", tok: Token{ExpiresAt: time.Now().Add(-time.Hour)}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tok.Expired(); got != tt.want {
				t.Errorf("Expired() = %v, want %v", got, tt.want)
			}
		})
	}
}
