package auth

import "testing"

func TestParseCallback(t *testing.T) {
	code, err := parseCallback("http://127.0.0.1:18787/callback?code=abc&state=s1", "s1")
	if err != nil || code != "abc" {
		t.Fatalf("%q %v", code, err)
	}
	if _, err := parseCallback("http://127.0.0.1:18787/callback?code=abc&state=zzz", "s1"); err == nil {
		t.Error("state mismatch должен давать ошибку")
	}
	if c, _ := parseCallback("rawcode", "s1"); c != "rawcode" {
		t.Error("голый код")
	}
	if _, err := parseCallback("http://x/callback?error=access_denied", "s1"); err == nil {
		t.Error("error должен давать ошибку")
	}
}
