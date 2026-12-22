package cli

import (
	"strings"
	"testing"
)

func TestLineDiff(t *testing.T) {
	if lineDiff("a\nb", "a\nb") != "" {
		t.Error("одинаковые тексты должны давать пустой diff")
	}
	d := lineDiff("x = 1\nprint(x)", "x = 2\nprint(x)")
	for _, want := range []string{"- x = 1", "+ x = 2", "  print(x)"} {
		if !strings.Contains(d, want) {
			t.Errorf("в diff нет %q:\n%s", want, d)
		}
	}
}

func TestSubtitleText(t *testing.T) {
	vtt := "WEBVTT\n\n1\n00:00:01.000 --> 00:00:03.000\nПривет, <i>мир</i>\n\n2\n00:00:03.000 --> 00:00:05.000\nПривет, мир\n\n3\n00:00:05.000 --> 00:00:06.000\nПока"
	if got := subtitleText(vtt); got != "Привет, мир Пока" {
		t.Errorf("got %q", got)
	}
}

func TestSlugAndExt(t *testing.T) {
	if s := slug(`Ввод/вывод: "данных"?`, 50); s != "Ввод_вывод_данных" {
		t.Errorf("slug = %q", s)
	}
	if extFor("python3.11") != "py" || extFor("c++17") != "cpp" || extFor("weird") != "txt" {
		t.Error("extFor")
	}
}
