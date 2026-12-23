package syllabus

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

func TestLoadAndFindLesson(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body any
		switch r.URL.Path {
		case "/api/courses/1":
			body = map[string]any{"courses": []any{map[string]any{"id": 1, "title": "SQL", "sections": []int{10}, "progress": "cp"}}}
		case "/api/sections":
			body = map[string]any{"sections": []any{map[string]any{"id": 10, "course": 1, "position": 1, "title": "Основы", "units": []int{100}, "progress": "sp"}}}
		case "/api/units":
			body = map[string]any{"units": []any{map[string]any{"id": 100, "section": 10, "lesson": 1000, "position": 1}}}
		case "/api/lessons":
			body = map[string]any{"lessons": []any{map[string]any{"id": 1000, "title": "GROUP BY", "steps": []int{5001}, "progress": "lp"}}}
		case "/api/steps":
			body = map[string]any{"steps": []any{map[string]any{"id": 5001, "lesson": 1000, "position": 1, "progress": "stp", "block": map[string]any{"name": "sql"}}}}
		case "/api/progresses":
			body = map[string]any{"progresses": []any{
				map[string]any{"id": "cp", "n_steps": 1, "n_steps_passed": 1},
				map[string]any{"id": "lp", "n_steps": 1, "n_steps_passed": 1},
				map[string]any{"id": "stp", "is_passed": true},
			}}
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	client := stepik.NewClient(stepik.WithBaseURL(srv.URL))
	tree, err := Load(context.Background(), client, 1, Options{WithSteps: true})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	sec, les, ok := tree.FindLesson(1000)
	if !ok {
		t.Fatal("FindLesson(1000) = false, want true")
	}
	if sec.Section.Title != "Основы" || !les.Done() {
		t.Errorf("section=%q done=%v, want Основы / true", sec.Section.Title, les.Done())
	}
	if len(les.Steps) != 1 || !les.Steps[0].Passed() {
		t.Errorf("steps = %+v, want 1 passed step", les.Steps)
	}
	if _, _, ok := tree.FindLesson(9999); ok {
		t.Error("FindLesson(9999) = true, want false")
	}
}
