package download

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	cmdtesting "github.com/idfedorov09/stepik-cli/internal/cmd/testing"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

func TestPickVideo(t *testing.T) {
	v := &stepik.Video{
		URLs: []stepik.VideoURL{
			{Quality: "360", URL: "u360"},
			{Quality: "540p", URL: "u540"},
			{Quality: "720", URL: "u720"},
		},
	}
	tests := []struct {
		want int
		url  string
	}{
		{720, "u720"},
		{1080, "u720"},
		{600, "u540"},
		{100, "u360"},
	}
	for _, tt := range tests {
		if got, _ := pickVideo(v, tt.want); got != tt.url {
			t.Errorf("pickVideo(%d) = %q, want %q", tt.want, got, tt.url)
		}
	}
	if got, _ := pickVideo(nil, 720); got != "" {
		t.Errorf("pickVideo(nil) = %q, want empty", got)
	}
}

func TestDownloadLessonAndResume(t *testing.T) {
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v720.mp4":
			_, _ = w.Write([]byte("VIDEO720"))
		case "/sub.vtt":
			_, _ = w.Write([]byte("WEBVTT\n\n1\n00:00:01.000 --> 00:00:02.000\nПривет\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer media.Close()

	f := cmdtesting.NewTestFactory(t)
	f.Handle("/api/lessons/100", cmdtesting.Envelope("lessons",
		map[string]any{"id": 100, "title": "Введение", "steps": []int{1, 2}},
	))
	f.Handle("/api/steps", cmdtesting.Envelope("steps",
		map[string]any{
			"id": 1, "lesson": 100, "position": 1,
			"block": map[string]any{
				"name": "video",
				"text": "<p>Лекция</p>",
				"video": map[string]any{
					"id":   10,
					"urls": []map[string]any{{"quality": "720", "url": media.URL + "/v720.mp4"}},
				},
				"subtitle_files": []map[string]any{{"language_code": "ru", "url": media.URL + "/sub.vtt"}},
			},
		},
		map[string]any{
			"id": 2, "lesson": 100, "position": 2,
			"block": map[string]any{"name": "choice", "text": "<p>Вопрос</p>"},
		},
	))

	dir := filepath.Join(t.TempDir(), "lesson")
	runOnce := func(format string) (Result, string) {
		t.Helper()
		streams, _, out, _ := iostreams.NewTest()
		parent := NewOptions(streams)
		parent.Dir = dir
		parent.Videos = true
		parent.TheoryOnly = true
		parent.httpClient = media.Client()
		parent.PrintFlags.OutputFormat = format

		lo := &LessonOptions{Options: parent}
		if err := lo.Complete(f, []string{"100"}); err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		if err := lo.Run(context.Background()); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if format != "json" {
			return Result{}, out.String()
		}
		var res Result
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("Unmarshal() error = %v\n%s", err, out)
		}
		return res, out.String()
	}

	got, _ := runOnce("json")
	want := Result{
		Dir: dir, Lessons: 1, Steps: 2,
		VideosDownloaded: 1, Subtitles: 1, VideoBytes: 8,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Result mismatch (-want +got):\n%s", diff)
	}

	// Quiz markdown is omitted under --theory-only, while video, subtitles and lesson.md exist.
	for _, name := range []string{"lesson.md", "step_01_1.md", "step_01_1.mp4", "step_01_1.ru.vtt", "step_01_1.ru.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected file %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "step_02_2.md")); !os.IsNotExist(err) {
		t.Errorf("quiz file should not exist with --theory-only, stat err = %v", err)
	}

	// Second run skips the already downloaded video.
	got2, _ := runOnce("json")
	if got2.VideosDownloaded != 0 || got2.VideosSkippedExisting != 1 {
		t.Errorf("resume result = %+v, want 0 downloaded / 1 skipped", got2)
	}

	_, human := runOnce("")
	if !strings.Contains(human, "Готово:") {
		t.Errorf("human output missing summary:\n%s", human)
	}
}
