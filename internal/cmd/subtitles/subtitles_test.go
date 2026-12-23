package subtitles

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
)

const vtt = "WEBVTT\n\n1\n00:00:01.000 --> 00:00:02.000\nПривет, <i>мир</i>\n\n2\n00:00:02.000 --> 00:00:03.000\nПривет, мир\nСегодня SQL\n"

func setup(t *testing.T) (*cmdtesting.TestFactory, *httptest.Server) {
	t.Helper()
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ru.vtt":
			w.Write([]byte(vtt))
		case "/en.vtt":
			w.Write([]byte("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(files.Close)
	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/steps/70", cmdtesting.Envelope("steps", map[string]any{
		"id": 70, "lesson": 7, "position": 1,
		"block": map[string]any{"name": "video", "subtitle_files": []map[string]any{
			{"language_code": "ru", "url": files.URL + "/ru.vtt"},
			{"language_code": "en", "url": files.URL + "/en.vtt"},
			{"language_code": "de", "url": files.URL + "/missing.vtt"},
		}},
	}))
	f.Handle("/api/steps/71", cmdtesting.Envelope("steps",
		map[string]any{"id": 71, "lesson": 7, "position": 2, "block": map[string]any{"name": "text"}}))
	return f, files
}

func run(t *testing.T, format, arg, lang string) (string, error) {
	t.Helper()
	f, files := setup(t)
	streams, _, out, _ := iostreams.NewTest()
	o := NewOptions(streams)
	o.HTTPClient = files.Client()
	o.PrintFlags.OutputFormat = format
	o.Lang = lang
	if err := o.Complete(f, []string{arg}); err != nil {
		return "", err
	}
	err := o.Run(context.Background())
	return out.String(), err
}

func TestRunJSON(t *testing.T) {
	langs := []string{"ru", "en", "de"}
	tests := []struct {
		name string
		lang string
		want Result
	}{
		{name: "default track", want: Result{StepID: 70, Language: "ru", Available: langs, Text: "Привет, мир Сегодня SQL"}},
		{name: "by language", lang: "en", want: Result{StepID: 70, Language: "en", Available: langs, Text: "Hello"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := run(t, "json", "70", tt.lang)
			if err != nil {
				t.Fatal(err)
			}
			var got Result
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("result mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHumanOutput(t *testing.T) {
	out, err := run(t, "", "70", "")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff("Привет, мир Сегодня SQL\n", out); diff != "" {
		t.Errorf("output mismatch (-want +got):\n%s", diff)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name string
		arg  string
		lang string
	}{
		{name: "no subtitles", arg: "71"},
		{name: "unknown language", arg: "70", lang: "fr"},
		{name: "download failure", arg: "70", lang: "de"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := run(t, "json", tt.arg, tt.lang); err == nil {
				t.Error("Run() succeeded, want error")
			}
		})
	}
}
