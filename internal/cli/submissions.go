package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
)

type SubView struct {
	ID       int             `json:"id"`
	StepID   int             `json:"step_id"`
	Time     string          `json:"time"`
	Status   string          `json:"status"`
	Score    float64         `json:"score"`
	Hint     string          `json:"hint,omitempty"`
	Feedback json.RawMessage `json:"feedback,omitempty"`
	Language string          `json:"language,omitempty"`
	Code     string          `json:"code,omitempty"`
	Reply    json.RawMessage `json:"reply,omitempty"`
	Dataset  json.RawMessage `json:"attempt_dataset,omitempty"`
}

func toSubView(s api.Submission, a *api.Attempt, withDataset bool) SubView {
	v := SubView{ID: s.ID, Time: s.Time, Status: s.Status, Score: float64(s.Score), Hint: s.Hint}
	if len(s.Feedback) > 0 && string(s.Feedback) != "null" && string(s.Feedback) != `""` {
		v.Feedback = s.Feedback
	}
	if a != nil {
		v.StepID = a.Step
		if withDataset {
			v.Dataset = a.Dataset
		}
	}
	var cr api.CodeReply
	if json.Unmarshal(s.Reply, &cr) == nil && cr.Code != "" {
		v.Language, v.Code = cr.Language, cr.Code
	} else if len(s.Reply) > 0 && string(s.Reply) != "null" {
		v.Reply = s.Reply
	}
	return v
}

func fetchAttempts(ctx context.Context, subs []api.Submission) (map[int]*api.Attempt, error) {
	var ids []int
	for _, s := range subs {
		ids = append(ids, s.Attempt)
	}
	as, err := api.ByIDs[api.Attempt](ctx, app.Client(), "attempts", api.IntIDs(ids))
	if err != nil {
		return nil, err
	}
	m := map[int]*api.Attempt{}
	for i := range as {
		m[as[i].ID] = &as[i]
	}
	return m, nil
}

func listSubs(ctx context.Context, uid int, step int, status string, limit int) ([]api.Submission, error) {
	q := url.Values{"user": {strconv.Itoa(uid)}, "order": {"desc"}}
	if step != 0 {
		q.Set("step", strconv.Itoa(step))
	}
	if status != "" {
		q.Set("status", status)
	}
	return api.List[api.Submission](ctx, app.Client(), "submissions", q, limit)
}

func newSubmissionsCmd() *cobra.Command {
	var stepArg, lessonArg, status string
	var limit int
	var showCode bool
	c := &cobra.Command{
		Use:   "submissions",
		Short: "Мои отправленные решения (по шагу или уроку)",
		Long: `История ваших решений с кодом/ответом, статусом, баллами и подсказкой грейдера.

  stepik submissions --step https://stepik.org/lesson/58852/step/3
  stepik submissions --lesson 290248
  stepik submissions --step 1015803 --status wrong --code`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			uid, err := app.UserID(ctx)
			if err != nil {
				return err
			}
			var subs []api.Submission
			switch {
			case stepArg != "":
				st, err := resolveStep(ctx, stepArg)
				if err != nil {
					return err
				}
				subs, err = listSubs(ctx, uid, st.ID, status, limit)
				if err != nil {
					return err
				}
			case lessonArg != "":
				lid, err := resolve.Lesson(lessonArg)
				if err != nil {
					return err
				}
				l, err := api.One[api.Lesson](ctx, app.Client(), "lessons", lid)
				if err != nil {
					return err
				}
				steps, err := api.ByIDs[api.Step](ctx, app.Client(), "steps", api.IntIDs(l.Steps))
				if err != nil {
					return err
				}
				var quiz []api.Step
				for _, s := range steps {
					if s.IsQuiz() {
						quiz = append(quiz, s)
					}
				}
				var mu sync.Mutex
				err = api.ForEach(ctx, 4, len(quiz), func(ctx context.Context, i int) error {
					r, err := listSubs(ctx, uid, quiz[i].ID, status, limit)
					mu.Lock()
					subs = append(subs, r...)
					mu.Unlock()
					return err
				})
				if err != nil {
					return err
				}
				sort.Slice(subs, func(i, j int) bool { return subs[i].Time > subs[j].Time })
				if limit > 0 && len(subs) > limit {
					subs = subs[:limit]
				}
			default:
				subs, err = listSubs(ctx, uid, 0, status, limit)
				if err != nil {
					return fmt.Errorf("глобальная лента решений недоступна (%w); укажите --step или --lesson", err)
				}
			}
			attempts, err := fetchAttempts(ctx, subs)
			if err != nil {
				return err
			}
			views := make([]SubView, 0, len(subs))
			for _, s := range subs {
				views = append(views, toSubView(s, attempts[s.Attempt], false))
			}
			return app.emit(views, func(w io.Writer) {
				if len(views) == 0 {
					fmt.Fprintln(w, "Решений не найдено.")
					return
				}
				tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tSTEP\tВРЕМЯ\tСТАТУС\tБАЛЛ\tЯЗЫК\tПОДСКАЗКА")
				for _, v := range views {
					fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%.0f\t%s\t%s\n", v.ID, v.StepID, fmtTime(v.Time), v.Status, v.Score, v.Language, trunc(v.Hint, 50))
				}
				tw.Flush()
				if showCode {
					for _, v := range views {
						printSubDetail(w, v, false)
					}
				}
			})
		},
	}
	c.Flags().StringVar(&stepArg, "step", "", "шаг: id или ссылка")
	c.Flags().StringVar(&lessonArg, "lesson", "", "урок: id или ссылка (все задачи урока)")
	c.Flags().StringVar(&status, "status", "", "фильтр по статусу: correct|wrong")
	c.Flags().IntVar(&limit, "limit", 20, "максимум решений")
	c.Flags().BoolVar(&showCode, "code", false, "показать код/ответ каждого решения")
	return c
}

func printSubDetail(w io.Writer, v SubView, header bool) {
	fmt.Fprintf(w, "\n--- решение %d (шаг %d) %s: %s, %.0f баллов ---\n", v.ID, v.StepID, fmtTime(v.Time), v.Status, v.Score)
	if v.Hint != "" {
		fmt.Fprintf(w, "Подсказка грейдера: %s\n", v.Hint)
	}
	if len(v.Feedback) > 0 {
		fmt.Fprintf(w, "Feedback: %s\n", v.Feedback)
	}
	if v.Code != "" {
		fmt.Fprintf(w, "```%s\n%s\n```\n", v.Language, strings.TrimRight(v.Code, "\n"))
	} else if len(v.Reply) > 0 {
		fmt.Fprintf(w, "Ответ: %s\n", v.Reply)
	}
}

func newSubmissionCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "submission <id>",
		Short: "Одно решение целиком: условие шага, мой ответ, вердикт",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := app.NeedAuth(); err != nil {
				return err
			}
			s, err := api.One[api.Submission](ctx, app.Client(), "submissions", args[0])
			if err != nil {
				return err
			}
			a, err := api.One[api.Attempt](ctx, app.Client(), "attempts", s.Attempt)
			if err != nil {
				return err
			}
			v := toSubView(*s, a, true)
			var stepText string
			if st, err := api.One[api.Step](ctx, app.Client(), "steps", a.Step); err == nil {
				stepText = htmlmd.Convert(st.Block.Text)
			}
			out := map[string]any{"submission": v, "step_text_markdown": stepText, "step_url": courseStepURL(ctx, a.Step)}
			return app.emit(out, func(w io.Writer) {
				fmt.Fprintf(w, "Условие (шаг %d):\n%s\n", v.StepID, stepText)
				if len(v.Dataset) > 0 {
					fmt.Fprintf(w, "\nДанные попытки: %s\n", v.Dataset)
				}
				printSubDetail(w, v, true)
			})
		},
	}
	c.AddCommand(newSubDiffCmd())
	return c
}

func courseStepURL(ctx context.Context, stepID int) string {
	if st, err := api.One[api.Step](ctx, app.Client(), "steps", stepID); err == nil {
		return stepURL(st.Lesson, st.Position)
	}
	return ""
}

func newSubDiffCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diff <id1> <id2>",
		Short: "Сравнить код двух моих решений (унифицированный diff)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := app.NeedAuth(); err != nil {
				return err
			}
			var codes [2]string
			for i, id := range args {
				s, err := api.One[api.Submission](ctx, app.Client(), "submissions", id)
				if err != nil {
					return err
				}
				var cr api.CodeReply
				if err := json.Unmarshal(s.Reply, &cr); err != nil || cr.Code == "" {
					codes[i] = string(s.Reply)
				} else {
					codes[i] = cr.Code
				}
			}
			d := lineDiff(codes[0], codes[1])
			return app.emit(map[string]any{"from": args[0], "to": args[1], "diff": d}, func(w io.Writer) {
				if d == "" {
					fmt.Fprintln(w, "Решения идентичны.")
					return
				}
				fmt.Fprintln(w, d)
			})
		},
	}
}

// lineDiff — построчный diff на основе LCS: "- " удалено, "+ " добавлено, "  " без изменений
// (общие участки длиннее 6 строк сворачиваются).
func lineDiff(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	n, m := len(x), len(y)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	type line struct{ op, s string }
	var ls []line
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case x[i] == y[j]:
			ls = append(ls, line{"  ", x[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ls = append(ls, line{"- ", x[i]})
			i++
		default:
			ls = append(ls, line{"+ ", y[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ls = append(ls, line{"- ", x[i]})
	}
	for ; j < m; j++ {
		ls = append(ls, line{"+ ", y[j]})
	}
	changed := false
	for _, l := range ls {
		if l.op != "  " {
			changed = true
		}
	}
	if !changed {
		return ""
	}
	var out []string
	for k := 0; k < len(ls); {
		if ls[k].op != "  " {
			out = append(out, ls[k].op+ls[k].s)
			k++
			continue
		}
		e := k
		for e < len(ls) && ls[e].op == "  " {
			e++
		}
		if e-k > 6 {
			for _, l := range ls[k : k+3] {
				out = append(out, l.op+l.s)
			}
			out = append(out, fmt.Sprintf("  … (%d одинаковых строк)", e-k-6))
			for _, l := range ls[e-3 : e] {
				out = append(out, l.op+l.s)
			}
		} else {
			for _, l := range ls[k:e] {
				out = append(out, l.op+l.s)
			}
		}
		k = e
	}
	return strings.Join(out, "\n")
}
