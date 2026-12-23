package cli

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
)

// ---------- прогресс и дерево курса ----------

type PInfo struct {
	Passed  int     `json:"steps_passed"`
	Total   int     `json:"steps_total"`
	Score   float64 `json:"score"`
	Cost    float64 `json:"cost"`
	Percent float64 `json:"percent"`
}

func pinfo(p *api.Progress) *PInfo {
	if p == nil {
		return nil
	}
	return &PInfo{p.NStepsPassed, p.NSteps, float64(p.Score), float64(p.Cost), pct(float64(p.Score), float64(p.Cost))}
}

type StepNode struct {
	Step api.Step
	Prog *api.Progress
}

type LessonNode struct {
	Unit   api.Unit
	Lesson api.Lesson
	Prog   *api.Progress
	Steps  []StepNode
}

type SectionNode struct {
	Sec     api.Section
	Prog    *api.Progress
	Lessons []LessonNode
}

type Tree struct {
	Course   *api.Course
	Prog     *api.Progress
	Sections []SectionNode
}

func progressMap(ctx context.Context, c *api.Client, ids []string) (map[string]*api.Progress, error) {
	seen := map[string]bool{}
	var uniq []string
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	ps, err := api.ByIDs[api.Progress](ctx, c, "progresses", uniq)
	if err != nil {
		return nil, err
	}
	m := make(map[string]*api.Progress, len(ps))
	for i := range ps {
		m[ps[i].ID] = &ps[i]
	}
	return m, nil
}

// loadTree собирает дерево курса: разделы → уроки (→ шаги) с прогрессом.
func loadTree(ctx context.Context, courseID int, withSteps bool) (*Tree, error) {
	c := app.Client()
	course, err := api.One[api.Course](ctx, c, "courses", courseID)
	if err != nil {
		return nil, err
	}
	secs, err := api.ByIDs[api.Section](ctx, c, "sections", api.IntIDs(course.Sections))
	if err != nil {
		return nil, err
	}
	secByID := map[int]api.Section{}
	var unitIDs []int
	for _, s := range secs {
		secByID[s.ID] = s
	}
	for _, sid := range course.Sections {
		unitIDs = append(unitIDs, secByID[sid].Units...)
	}
	units, err := api.ByIDs[api.Unit](ctx, c, "units", api.IntIDs(unitIDs))
	if err != nil {
		return nil, err
	}
	unitByID := map[int]api.Unit{}
	var lessonIDs []int
	for _, u := range units {
		unitByID[u.ID] = u
		lessonIDs = append(lessonIDs, u.Lesson)
	}
	lessons, err := api.ByIDs[api.Lesson](ctx, c, "lessons", api.IntIDs(lessonIDs))
	if err != nil {
		return nil, err
	}
	lessonByID := map[int]api.Lesson{}
	var stepIDs []int
	for _, l := range lessons {
		lessonByID[l.ID] = l
		stepIDs = append(stepIDs, l.Steps...)
	}
	var steps []api.Step
	stepByID := map[int]api.Step{}
	if withSteps {
		steps, err = api.ByIDs[api.Step](ctx, c, "steps", api.IntIDs(stepIDs))
		if err != nil {
			return nil, err
		}
		for _, s := range steps {
			stepByID[s.ID] = s
		}
	}

	pids := []string{course.Progress}
	for _, s := range secs {
		pids = append(pids, s.Progress)
	}
	for _, l := range lessons {
		pids = append(pids, l.Progress)
	}
	for _, s := range steps {
		pids = append(pids, s.Progress)
	}
	pm, err := progressMap(ctx, c, pids)
	if err != nil {
		return nil, err
	}

	t := &Tree{Course: course, Prog: pm[course.Progress]}
	for _, sid := range course.Sections {
		sec, ok := secByID[sid]
		if !ok {
			continue
		}
		sn := SectionNode{Sec: sec, Prog: pm[sec.Progress]}
		for _, uid := range sec.Units {
			u, ok := unitByID[uid]
			if !ok {
				continue
			}
			l, ok := lessonByID[u.Lesson]
			if !ok {
				continue
			}
			ln := LessonNode{Unit: u, Lesson: l, Prog: pm[l.Progress]}
			if withSteps {
				for _, stid := range l.Steps {
					if st, ok := stepByID[stid]; ok {
						ln.Steps = append(ln.Steps, StepNode{st, pm[st.Progress]})
					}
				}
			}
			sn.Lessons = append(sn.Lessons, ln)
		}
		t.Sections = append(t.Sections, sn)
	}
	return t, nil
}

// ---------- me ----------

func newMeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "me",
		Short: "Мой профиль: репутация, знания, решённые шаги",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			uid, err := app.UserID(ctx)
			if err != nil {
				return err
			}
			u, err := api.One[api.User](ctx, app.Client(), "users", uid)
			if err != nil {
				return err
			}
			return app.emit(u, func(w io.Writer) {
				fmt.Fprintf(w, "%s (id %d, @%s)\n", u.FullName, u.ID, u.Alias)
				fmt.Fprintf(w, "На платформе с: %s\n", fmtTime(u.JoinDate))
				fmt.Fprintf(w, "Решено шагов: %d | Знания: %d | Репутация: %d\n", u.Solved, u.Knowledge, u.Reputation)
				if u.ShortBio != "" {
					fmt.Fprintf(w, "О себе: %s\n", u.ShortBio)
				}
			})
		},
	}
}

// ---------- activity ----------

func newActivityCmd() *cobra.Command {
	var days int
	c := &cobra.Command{
		Use:   "activity",
		Short: "Моя активность по дням (решённые шаги) и стрик",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			uid, err := app.UserID(ctx)
			if err != nil {
				return err
			}
			acts, err := api.List[api.Activity](ctx, app.Client(), "user-activities", url.Values{"user": {strconv.Itoa(uid)}}, 1)
			if err != nil {
				return err
			}
			if len(acts) == 0 {
				return fmt.Errorf("активность не найдена")
			}
			a := acts[0]
			pins := a.Pins
			if days > 0 && len(pins) > days {
				pins = pins[len(pins)-days:]
			}
			sum := func(n int) int {
				s := 0
				for i := max(0, len(a.Pins)-n); i < len(a.Pins); i++ {
					s += a.Pins[i]
				}
				return s
			}
			out := map[string]any{
				"current_streak": a.CurrentStreak, "longest_streak": a.LongestStreak,
				"last_7_days": sum(7), "last_30_days": sum(30), "last_365_days": sum(365),
				"daily": pins, "daily_note": "последний элемент — сегодня, порядок от старых к новым",
			}
			return app.emit(out, func(w io.Writer) {
				today := 0
				if len(a.Pins) > 0 {
					today = a.Pins[len(a.Pins)-1]
				}
				fmt.Fprintf(w, "Сегодня решено: %d\nТекущий стрик: %d дн. (рекорд %d)\n", today, a.CurrentStreak, a.LongestStreak)
				fmt.Fprintf(w, "За 7 дней: %d | 30 дней: %d | год: %d\n", sum(7), sum(30), sum(365))
				fmt.Fprintf(w, "Последние %d дн.: %v\n", len(pins), pins)
			})
		},
	}
	c.Flags().IntVar(&days, "days", 14, "сколько последних дней показать")
	return c
}

// ---------- courses ----------

type CourseRow struct {
	ID            int      `json:"id"`
	Title         string   `json:"title"`
	URL           string   `json:"url"`
	Enrolled      bool     `json:"enrolled"`
	Favorite      bool     `json:"favorite"`
	Archived      bool     `json:"archived"`
	Passed        int      `json:"steps_passed"`
	Total         int      `json:"steps_total"`
	Score         float64  `json:"score"`
	Cost          float64  `json:"cost"`
	Percent       float64  `json:"percent"`
	LastViewed    string   `json:"last_viewed,omitempty"`
	ToCertificate *float64 `json:"points_to_certificate,omitempty"`
	ToDistinction *float64 `json:"points_to_distinction,omitempty"`
}

func newCoursesCmd() *cobra.Command {
	var all, archived, favorite bool
	c := &cobra.Command{
		Use:   "courses",
		Short: "Мои курсы с прогрессом",
		Long:  "Список курсов, на которые вы записаны, с прогрессом, баллами и временем последнего просмотра.",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := app.NeedAuth(); err != nil {
				return err
			}
			cl := app.Client()
			ucs, err := api.List[api.UserCourse](ctx, cl, "user-courses", nil, 0)
			if err != nil {
				return err
			}
			var ids []int
			ucBy := map[int]api.UserCourse{}
			for _, uc := range ucs {
				ucBy[uc.Course] = uc
				ids = append(ids, uc.Course)
			}
			courses, err := api.ByIDs[api.Course](ctx, cl, "courses", api.IntIDs(ids))
			if err != nil {
				return err
			}
			var pids []string
			for _, c := range courses {
				pids = append(pids, c.Progress)
			}
			pm, err := progressMap(ctx, cl, pids)
			if err != nil {
				return err
			}
			var rows []CourseRow
			for _, co := range courses {
				uc := ucBy[co.ID]
				enrolled := co.Enrollment != nil
				if !all && !enrolled {
					continue
				}
				if uc.IsArchived != archived && !all {
					continue
				}
				if favorite && !uc.IsFavorite {
					continue
				}
				r := CourseRow{ID: co.ID, Title: co.Title, URL: courseURL(co.ID), Enrolled: enrolled,
					Favorite: uc.IsFavorite, Archived: uc.IsArchived, LastViewed: string(uc.LastViewed)}
				if p := pm[co.Progress]; p != nil {
					r.Passed, r.Total, r.Score, r.Cost = p.NStepsPassed, p.NSteps, float64(p.Score), float64(p.Cost)
					r.Percent = pct(r.Score, r.Cost)
					if p.LastViewed != "" {
						r.LastViewed = string(p.LastViewed)
					}
					if co.CertificateRegular != nil && float64(*co.CertificateRegular) > 0 {
						v := max(0, float64(*co.CertificateRegular)-r.Score)
						r.ToCertificate = &v
					}
					if co.CertificateDistinction != nil && float64(*co.CertificateDistinction) > 0 {
						v := max(0, float64(*co.CertificateDistinction)-r.Score)
						r.ToDistinction = &v
					}
				}
				rows = append(rows, r)
			}
			sort.Slice(rows, func(i, j int) bool { return rows[i].LastViewed > rows[j].LastViewed })
			return app.emit(rows, func(w io.Writer) {
				if len(rows) == 0 {
					fmt.Fprintln(w, "Курсов не найдено.")
					return
				}
				tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tКУРС\tШАГИ\tБАЛЛЫ\t%\tДО СЕРТ.\tПОСЛЕДНИЙ ПРОСМОТР")
				for _, r := range rows {
					cert := "-"
					if r.ToCertificate != nil {
						cert = fmt.Sprintf("%.0f", *r.ToCertificate)
					}
					fmt.Fprintf(tw, "%d\t%s\t%d/%d\t%.0f/%.0f\t%.0f%%\t%s\t%s\n", r.ID, trunc(r.Title, 48), r.Passed, r.Total, r.Score, r.Cost, r.Percent, cert, fmtTime(r.LastViewed))
				}
				tw.Flush()
			})
		},
	}
	c.Flags().BoolVar(&all, "all", false, "включая курсы без записи и архивные")
	c.Flags().BoolVar(&archived, "archived", false, "показать архивные")
	c.Flags().BoolVar(&favorite, "favorite", false, "только избранные")
	return c
}
