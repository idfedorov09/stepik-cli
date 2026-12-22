package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
)

// resolveStep превращает id шага или ссылку (в т.ч. /lesson/X/step/N) в Step.
func resolveStep(ctx context.Context, s string) (*api.Step, error) {
	r, err := resolve.Parse(s)
	if err != nil {
		return nil, err
	}
	c := app.Client()
	switch r.Kind {
	case resolve.KindLessonStep:
		l, err := api.One[api.Lesson](ctx, c, "lessons", r.ID)
		if err != nil {
			return nil, err
		}
		if r.Pos < 1 || r.Pos > len(l.Steps) {
			return nil, fmt.Errorf("в уроке %d нет шага %d (всего %d)", r.ID, r.Pos, len(l.Steps))
		}
		return api.One[api.Step](ctx, c, "steps", l.Steps[r.Pos-1])
	case resolve.KindUnknown:
		return api.One[api.Step](ctx, c, "steps", r.ID)
	}
	return nil, fmt.Errorf("%q — не ссылка на шаг", s)
}

// ---------- lesson ----------

type LessonView struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	Minutes  int       `json:"estimated_minutes,omitempty"`
	Progress *PInfo    `json:"progress,omitempty"`
	Steps    []StepOut `json:"steps"`
}

func newLessonCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "lesson <id|url>",
		Short: "Урок: список шагов с типами и моим статусом",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := resolve.Lesson(args[0])
			if err != nil {
				return err
			}
			c := app.Client()
			l, err := api.One[api.Lesson](ctx, c, "lessons", id)
			if err != nil {
				return err
			}
			steps, err := api.ByIDs[api.Step](ctx, c, "steps", api.IntIDs(l.Steps))
			if err != nil {
				return err
			}
			byID := map[int]api.Step{}
			pids := []string{l.Progress}
			for _, s := range steps {
				byID[s.ID] = s
				pids = append(pids, s.Progress)
			}
			pm, err := progressMap(ctx, c, pids)
			if err != nil {
				return err
			}
			v := LessonView{ID: l.ID, Title: l.Title, URL: fmt.Sprintf("https://stepik.org/lesson/%d", l.ID), Minutes: l.TimeToComplete / 60, Progress: pinfo(pm[l.Progress])}
			for _, sid := range l.Steps {
				st := byID[sid]
				v.Steps = append(v.Steps, stepOut(StepNode{st, pm[st.Progress]}))
			}
			return app.emit(v, func(w io.Writer) {
				fmt.Fprintf(w, "%s (id %d)\n%s\n", v.Title, v.ID, v.URL)
				if p := v.Progress; p != nil {
					fmt.Fprintf(w, "Прогресс: %d/%d шагов\n", p.Passed, p.Total)
				}
				for _, s := range v.Steps {
					m := "○"
					if s.Passed {
						m = "✓"
					}
					fmt.Fprintf(w, "  %s %2d  %-12s step %d  %.0f/%.0f\n", m, s.Position, s.Type, s.ID, s.Score, s.Cost)
				}
			})
		},
	}
}

// ---------- step ----------

type VideoOut struct {
	Duration  int               `json:"duration_sec"`
	URLs      map[string]string `json:"urls,omitempty"`
	Subtitles []string          `json:"subtitle_languages,omitempty"`
}

type StepView struct {
	ID          int             `json:"id"`
	LessonID    int             `json:"lesson_id"`
	Lesson      string          `json:"lesson_title,omitempty"`
	Position    int             `json:"position"`
	Type        string          `json:"type"`
	URL         string          `json:"url"`
	Passed      bool            `json:"passed"`
	Score       float64         `json:"score"`
	Cost        float64         `json:"cost"`
	Text        string          `json:"text_markdown"`
	Options     json.RawMessage `json:"options,omitempty"`
	Video       *VideoOut       `json:"video,omitempty"`
	Comments    int             `json:"comments_count"`
	CorrectPct  float64         `json:"correct_ratio_percent"`
	MaxAttempts int             `json:"max_submissions,omitempty"`
}

func newStepCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "step <id|url>",
		Short: "Шаг: условие (Markdown), тип, шаблоны кода, мой статус",
		Long: `Подробности шага. Принимает id шага или ссылку из браузера
(например https://stepik.org/lesson/58852/step/3 — «3» это позиция в уроке).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			st, err := resolveStep(ctx, args[0])
			if err != nil {
				return err
			}
			c := app.Client()
			v := StepView{ID: st.ID, LessonID: st.Lesson, Position: st.Position, Type: st.Block.Name,
				URL: stepURL(st.Lesson, st.Position), Text: htmlmd.Convert(st.Block.Text),
				Comments: st.Discussions, CorrectPct: float64(int(st.CorrectRatio*1000+0.5)) / 10, MaxAttempts: st.MaxSubmissions}
			if len(st.Block.Options) > 2 && string(st.Block.Options) != "null" {
				v.Options = st.Block.Options
			}
			if l, err := api.One[api.Lesson](ctx, c, "lessons", st.Lesson); err == nil {
				v.Lesson = l.Title
			}
			if pm, err := progressMap(ctx, c, []string{st.Progress}); err == nil {
				if p := pm[st.Progress]; p != nil {
					v.Passed, v.Score, v.Cost = p.IsPassed, float64(p.Score), float64(p.Cost)
				}
			}
			if vid := st.Block.Video; vid != nil {
				vo := &VideoOut{Duration: vid.Duration, URLs: map[string]string{}}
				for _, u := range vid.Urls {
					vo.URLs[u.Quality] = u.URL
				}
				for _, s := range st.Block.Subtitles {
					vo.Subtitles = append(vo.Subtitles, s.Language)
				}
				v.Video = vo
			}
			return app.emit(v, func(w io.Writer) {
				fmt.Fprintf(w, "Шаг %d.%d — %s  (step id %d)\n", v.LessonID, v.Position, v.Type, v.ID)
				if v.Lesson != "" {
					fmt.Fprintf(w, "Урок: %s\n", v.Lesson)
				}
				fmt.Fprintf(w, "%s\n", v.URL)
				status := "не решён"
				if v.Passed {
					status = "пройден"
				}
				fmt.Fprintf(w, "Статус: %s | баллы %.0f/%.0f | верно у %.1f%% | комментариев %d\n", status, v.Score, v.Cost, v.CorrectPct, v.Comments)
				if v.MaxAttempts > 0 {
					fmt.Fprintf(w, "Лимит попыток: %d\n", v.MaxAttempts)
				}
				fmt.Fprintf(w, "\n%s\n", v.Text)
				if v.Video != nil {
					fmt.Fprintf(w, "\nВидео: %d сек, субтитры: %v\n", v.Video.Duration, v.Video.Subtitles)
					q := make([]string, 0)
					for k := range v.Video.URLs {
						q = append(q, k)
					}
					sort.Strings(q)
					if len(q) > 0 {
						fmt.Fprintf(w, "  %sp: %s\n", q[len(q)-1], v.Video.URLs[q[len(q)-1]])
					}
				}
				printCodeOptions(w, v.Options)
			})
		},
	}
	return c
}

func printCodeOptions(w io.Writer, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var o map[string]any
	if json.Unmarshal(raw, &o) != nil {
		return
	}
	if t, ok := o["execution_time_limit"]; ok {
		fmt.Fprintf(w, "\nЛимит времени: %v c, памяти: %v МБ\n", t, o["execution_memory_limit"])
	}
	if s, ok := o["samples"].([]any); ok {
		for i, p := range s {
			if pair, ok := p.([]any); ok && len(pair) == 2 {
				fmt.Fprintf(w, "\nПример %d\n  Вход:\n%s\n  Выход:\n%s\n", i+1, indent(fmt.Sprint(pair[0])), indent(fmt.Sprint(pair[1])))
			}
		}
	}
	if t, ok := o["code_templates"].(map[string]any); ok && len(t) > 0 {
		var langs []string
		for k := range t {
			langs = append(langs, k)
		}
		sort.Strings(langs)
		fmt.Fprintf(w, "\nЯзыки: %s\n(шаблоны кода — в --json, поле options.code_templates)\n", strings.Join(langs, ", "))
	}
}

func indent(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    ")
}

// ---------- subtitles ----------

var (
	tsLine  = regexp.MustCompile(`^\d{1,2}:\d{2}(:\d{2})?[.,]\d{3}\s+-->`)
	numLine = regexp.MustCompile(`^\d+$`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
)

func subtitleText(raw string) string {
	var out []string
	last := ""
	for _, l := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l == "WEBVTT" || tsLine.MatchString(l) || numLine.MatchString(l) || strings.HasPrefix(l, "NOTE") || strings.HasPrefix(l, "Kind:") || strings.HasPrefix(l, "Language:") {
			continue
		}
		l = strings.TrimSpace(tagRe.ReplaceAllString(l, ""))
		if l != "" && l != last {
			out = append(out, l)
			last = l
		}
	}
	return strings.Join(out, " ")
}

func newSubtitlesCmd() *cobra.Command {
	var lang string
	c := &cobra.Command{
		Use:   "subtitles <step id|url>",
		Short: "Субтитры видеошага как чистый текст (агент может «прочитать» лекцию)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			st, err := resolveStep(ctx, args[0])
			if err != nil {
				return err
			}
			if len(st.Block.Subtitles) == 0 {
				return fmt.Errorf("у шага %d нет субтитров (тип %q)", st.ID, st.Block.Name)
			}
			sub := st.Block.Subtitles[0]
			var langs []string
			for _, s := range st.Block.Subtitles {
				langs = append(langs, s.Language)
				if lang != "" && s.Language == lang {
					sub = s
				}
			}
			if lang != "" && sub.Language != lang {
				return fmt.Errorf("нет субтитров %q, доступны: %v", lang, langs)
			}
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, sub.URL, nil)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			if err != nil {
				return err
			}
			text := subtitleText(string(b))
			return app.emit(map[string]any{"step_id": st.ID, "language": sub.Language, "available": langs, "text": text},
				func(w io.Writer) { fmt.Fprintln(w, text) })
		},
	}
	c.Flags().StringVar(&lang, "lang", "", "язык субтитров (например ru, en)")
	return c
}
