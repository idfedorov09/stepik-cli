package filename

import "testing"

func TestSanitize(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{`Ввод/вывод: "данных"?`, 50, "Ввод_вывод_данных"},
		{"  ", 10, "untitled"},
		{"abcdef", 3, "abc"},
		{"v1.2-final", 20, "v1.2-final"},
	}
	for _, tt := range tests {
		if got := Sanitize(tt.in, tt.max); got != tt.want {
			t.Errorf("Sanitize(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

func TestExtForLanguage(t *testing.T) {
	tests := map[string]string{
		"python3.11": "py",
		"c++17":      "cpp",
		"C":          "c",
		"java21":     "java",
		"weird":      "txt",
		"PostgreSQL": "sql",
	}
	for in, want := range tests {
		if got := ExtForLanguage(in); got != want {
			t.Errorf("ExtForLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}
