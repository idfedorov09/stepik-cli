package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
)

type StepOut struct {
	ID       int     `json:"id"`
	Position int     `json:"position"`
	Type     string  `json:"type"`
	Passed   bool    `json:"passed"`
	Score    float64 `json:"score"`
	Cost     float64 `json:"cost"`
	URL      string  `json:"url"`
}

type LessonOut struct {
	ID     int       `json:"id"`
	UnitID int       `json:"unit_id"`
	Title  string    `json:"title"`
	URL    string    `json:"url"`
	Passed int       `json:"steps_passed"`
	Total  int       `json:"steps_total"`
	Done   bool      `json:"done"`
	Steps  []StepOut `json:"steps,omitempty"`
}

type SectionOut struct {
	ID           int         `json:"id"`
	Position     int         `json:"position"`
	Title        string      `json:"title"`
	IsExam       bool        `json:"is_exam,omitempty"`
	SoftDeadline string      `json:"soft_deadline,omitempty"`
	HardDeadline string      `json:"hard_deadline,omitempty"`
	Passed       int         `json:"steps_passed"`
	Total        int         `json:"steps_total"`
	Lessons      []LessonOut `json:"lessons"`
}

type CourseOut struct {
	ID       int          `json:"id"`
	Title    string       `json:"title"`
	URL      string       `json:"url"`
	Enrolled bool         `json:"enrolled"`
	Progress *PInfo       `json:"progress,omitempty"`
	Sections []SectionOut `json:"sections"`
}

func stepOut(sn StepNode) StepOut {
	o := StepOut{ID: sn.Step.ID, Position: sn.Step.Position, Type: sn.Step.Block.Name, URL: stepURL(sn.Step.Lesson, sn.Step.Position)}
	if sn.Prog != nil {
		o.Passed, o.Score, o.Cost = sn.Prog.IsPassed, float64(sn.Prog.Score), float64(sn.Prog.Cost)
	}
	return o
}

func (t *Tree) out() CourseOut {
	co := CourseOut{ID: t.Course.ID, Title: t.Course.Title, URL: courseURL(t.Course.ID), Enrolled: t.Course.Enrollment != nil, Progress: pinfo(t.Prog)}
	for _, s := range t.Sections {
		so := SectionOut{ID: s.Sec.ID, Position: s.Sec.Position, Title: s.Sec.Title, IsExam: s.Sec.IsExam,
			SoftDeadline: s.Sec.SoftDeadline, HardDeadline: s.Sec.HardDeadline}
		if s.Prog != nil {
			so.Passed, so.Total = s.Prog.NStepsPassed, s.Prog.NSteps
		}
		for _, l := range s.Lessons {
			lo := LessonOut{ID: l.Lesson.ID, UnitID: l.Unit.ID, Title: l.Lesson.Title, URL: fmt.Sprintf("https://stepik.org/lesson/%d", l.Lesson.ID), Total: len(l.Lesson.Steps)}
			if l.Prog != nil {
				lo.Passed, lo.Total = l.Prog.NStepsPassed, l.Prog.NSteps
			}
			lo.Done = lo.Total > 0 && lo.Passed >= lo.Total
			for _, st := range l.Steps {
				lo.Steps = append(lo.Steps, stepOut(st))
			}
			so.Lessons = append(so.Lessons, lo)
		}
		co.Sections = append(co.Sections, so)
	}
	return co
}

func mark(passed, total int) string {
	switch {
	case total > 0 && passed >= total:
		return "✓"
	case passed > 0:
		return "◐"
	}
	return "○"
}

func newCourseCmd() *cobra.Command {
	var steps bool
	c := &cobra.Command{
		Use:   "course <id|url>",
		Short: "Программа курса: разделы, уроки и мой прогресс",
		Long: `Дерево курса (раздел → урок [→ шаг]) с прогрессом по каждому узлу.
По умолчанию — до уровня уроков; --steps раскрывает шаги (больше запросов).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolve.Course(args[0])
			if err != nil {
				return err
			}
			t, err := loadTree(cmd.Context(), id, steps)
			if err != nil {
				return err
			}
			co := t.out()
			return app.emit(co, func(w io.Writer) {
				fmt.Fprintf(w, "%s (id %d)\n%s\n", co.Title, co.ID, co.URL)
				if p := co.Progress; p != nil {
					fmt.Fprintf(w, "Прогресс: %d/%d шагов, %.0f/%.0f баллов (%.0f%%)\n", p.Passed, p.Total, p.Score, p.Cost, p.Percent)
				}
				for _, s := range co.Sections {
					dl := ""
					if s.HardDeadline != "" || s.SoftDeadline != "" {
						dl = "  дедлайн: " + fmtTime(firstNonEmpty(s.SoftDeadline, s.HardDeadline))
						if s.SoftDeadline != "" && s.HardDeadline != "" {
							dl += " / жёсткий " + fmtTime(s.HardDeadline)
						}
					}
					fmt.Fprintf(w, "\n%s %d. %s  [%d/%d]%s\n", mark(s.Passed, s.Total), s.Position, s.Title, s.Passed, s.Total, dl)
					for _, l := range s.Lessons {
						fmt.Fprintf(w, "    %s %d  %s  [%d/%d]\n", mark(l.Passed, l.Total), l.ID, l.Title, l.Passed, l.Total)
						for _, st := range l.Steps {
							m := "○"
							if st.Passed {
								m = "✓"
							}
							fmt.Fprintf(w, "        %s %d.%d  step %d  (%s)\n", m, l.ID, st.Position, st.ID, st.Type)
						}
					}
				}
			})
		},
	}
	c.Flags().BoolVar(&steps, "steps", false, "раскрыть шаги внутри уроков")
	return c
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// ---------- info ----------

type CourseInfo struct {
	ID             int      `json:"id"`
	Title          string   `json:"title"`
	URL            string   `json:"url"`
	Summary        string   `json:"summary"`
	Description    string   `json:"description,omitempty"`
	Requirements   string   `json:"requirements,omitempty"`
	TargetAudience string   `json:"target_audience,omitempty"`
	Workload       string   `json:"workload,omitempty"`
	Language       string   `json:"language"`
	Difficulty     string   `json:"difficulty,omitempty"`
	Learners       int      `json:"learners_count"`
	Rating         float64  `json:"rating,omitempty"`
	RatingCount    int      `json:"rating_count,omitempty"`
	Paid           bool     `json:"is_paid"`
	Price          any      `json:"price,omitempty"`
	Authors        []string `json:"authors,omitempty"`
	Enrolled       bool     `json:"enrolled"`
	Sections       int      `json:"sections"`
	Units          int      `json:"lessons"`
	CertRegular    *float64 `json:"certificate_regular_points,omitempty"`
	CertDistinct   *float64 `json:"certificate_distinction_points,omitempty"`
}

func buildCourseInfo(cmd *cobra.Command, co *api.Course, full bool) CourseInfo {
	ctx := cmd.Context()
	ci := CourseInfo{ID: co.ID, Title: co.Title, URL: courseURL(co.ID), Summary: co.Summary,
		Workload: co.Workload, Language: co.Language, Difficulty: co.Difficulty, Learners: co.LearnersCount,
		Paid: co.IsPaid, Price: co.Price, Enrolled: co.Enrollment != nil, Sections: len(co.Sections), Units: co.TotalUnits}
	if full {
		ci.Description = htmlmd.Convert(co.Description)
		ci.Requirements = htmlmd.Convert(co.Requirements)
		ci.TargetAudience = htmlmd.Convert(co.TargetAudience)
	}
	if co.CertificateRegular != nil {
		v := float64(*co.CertificateRegular)
		ci.CertRegular = &v
	}
	if co.CertificateDistinction != nil {
		v := float64(*co.CertificateDistinction)
		ci.CertDistinct = &v
	}
	if co.ReviewSummary != 0 {
		if rs, err := api.One[api.ReviewSummary](ctx, app.Client(), "course-review-summaries", co.ReviewSummary); err == nil {
			ci.Rating, ci.RatingCount = rs.Average, rs.Count
		}
	}
	if len(co.Authors) > 0 {
		if us, err := api.ByIDs[api.User](ctx, app.Client(), "users", api.IntIDs(co.Authors)); err == nil {
			for _, u := range us {
				ci.Authors = append(ci.Authors, u.FullName)
			}
		}
	}
	return ci
}

func newInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <id|url>",
		Short: "Описание курса: автор, рейтинг, требования, цена",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolve.Course(args[0])
			if err != nil {
				return err
			}
			co, err := api.One[api.Course](cmd.Context(), app.Client(), "courses", id)
			if err != nil {
				return err
			}
			ci := buildCourseInfo(cmd, co, true)
			return app.emit(ci, func(w io.Writer) {
				fmt.Fprintf(w, "%s (id %d)\n%s\n\n", ci.Title, ci.ID, ci.URL)
				fmt.Fprintf(w, "%s\n\n", ci.Summary)
				fmt.Fprintf(w, "Авторы: %s\n", strings.Join(ci.Authors, ", "))
				fmt.Fprintf(w, "Язык: %s | Слушателей: %d | Рейтинг: %.2f (%d)\n", ci.Language, ci.Learners, ci.Rating, ci.RatingCount)
				fmt.Fprintf(w, "Разделов: %d | Уроков: %d | Нагрузка: %s | Платный: %v\n", ci.Sections, ci.Units, ci.Workload, ci.Paid)
				if ci.CertRegular != nil {
					fmt.Fprintf(w, "Сертификат: от %.0f баллов\n", *ci.CertRegular)
				}
				fmt.Fprintf(w, "Вы записаны: %v\n", ci.Enrolled)
				if ci.TargetAudience != "" {
					fmt.Fprintf(w, "\nДля кого:\n%s\n", ci.TargetAudience)
				}
				if ci.Requirements != "" {
					fmt.Fprintf(w, "\nТребования:\n%s\n", ci.Requirements)
				}
				if ci.Description != "" {
					fmt.Fprintf(w, "\nОписание:\n%s\n", ci.Description)
				}
			})
		},
	}
}

// ---------- next ----------

type NextOut struct {
	Course       string   `json:"course"`
	CourseID     int      `json:"course_id"`
	Complete     bool     `json:"course_complete"`
	LastViewed   *StepRef `json:"last_viewed_step,omitempty"`
	Next         *StepRef `json:"next_step,omitempty"`
	NextUnsolved *StepRef `json:"next_unsolved_quiz,omitempty"`
}

type StepRef struct {
	StepID   int    `json:"step_id"`
	LessonID int    `json:"lesson_id"`
	Lesson   string `json:"lesson_title,omitempty"`
	Section  string `json:"section_title,omitempty"`
	Position int    `json:"position"`
	Type     string `json:"type,omitempty"`
	URL      string `json:"url"`
}

func newNextCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "next <course id|url>",
		Short: "Где я остановился и какой шаг следующий",
		Long: `Показывает последний просмотренный шаг и первый ещё не пройденный шаг курса
(next_step), а также первую непроверенную задачу (next_unsolved_quiz).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := resolve.Course(args[0])
			if err != nil {
				return err
			}
			if err := app.NeedAuth(); err != nil {
				return err
			}
			cl := app.Client()
			t, err := loadTree(ctx, id, false)
			if err != nil {
				return err
			}
			out := NextOut{Course: t.Course.Title, CourseID: id}

			if ls := t.Course.LastStep; ls != "" {
				if lss, err := api.ByIDs[api.LastStep](ctx, cl, "last-steps", []string{ls}); err == nil && len(lss) > 0 && lss[0].Step != 0 {
					if st, err := api.One[api.Step](ctx, cl, "steps", lss[0].Step); err == nil {
						out.LastViewed = &StepRef{StepID: st.ID, LessonID: st.Lesson, Position: st.Position, Type: st.Block.Name, URL: stepURL(st.Lesson, st.Position)}
						for _, s := range t.Sections {
							for _, l := range s.Lessons {
								if l.Lesson.ID == st.Lesson {
									out.LastViewed.Lesson, out.LastViewed.Section = l.Lesson.Title, s.Sec.Title
								}
							}
						}
					}
				}
			}

			// идём по урокам по порядку, раскрывая только незавершённые, пока не найдём оба шага
		outer:
			for _, s := range t.Sections {
				for _, l := range s.Lessons {
					if l.Prog != nil && l.Prog.NSteps > 0 && l.Prog.NStepsPassed >= l.Prog.NSteps {
						continue
					}
					steps, err := api.ByIDs[api.Step](ctx, cl, "steps", api.IntIDs(l.Lesson.Steps))
					if err != nil {
						return err
					}
					byID := map[int]api.Step{}
					var pids []string
					for _, st := range steps {
						byID[st.ID] = st
						pids = append(pids, st.Progress)
					}
					pm, err := progressMap(ctx, cl, pids)
					if err != nil {
						return err
					}
					for _, sid := range l.Lesson.Steps {
						st := byID[sid]
						if p := pm[st.Progress]; p != nil && p.IsPassed {
							continue
						}
						ref := &StepRef{StepID: st.ID, LessonID: l.Lesson.ID, Lesson: l.Lesson.Title, Section: s.Sec.Title, Position: st.Position, Type: st.Block.Name, URL: stepURL(l.Lesson.ID, st.Position)}
						if out.Next == nil {
							out.Next = ref
						}
						if st.IsQuiz() && out.NextUnsolved == nil {
							out.NextUnsolved = ref
						}
						if out.Next != nil && out.NextUnsolved != nil {
							break outer
						}
					}
				}
			}
			out.Complete = out.Next == nil
			return app.emit(out, func(w io.Writer) {
				fmt.Fprintf(w, "Курс: %s (id %d)\n", out.Course, id)
				pr := func(label string, r *StepRef) {
					if r == nil {
						return
					}
					fmt.Fprintf(w, "%s: %s / %s — шаг %d (%s)\n  step id %d  %s\n", label, r.Section, r.Lesson, r.Position, r.Type, r.StepID, r.URL)
				}
				pr("Последний просмотренный", out.LastViewed)
				if out.Complete {
					fmt.Fprintln(w, "Курс пройден полностью 🎉")
					return
				}
				pr("Следующий шаг", out.Next)
				pr("Следующая нерешённая задача", out.NextUnsolved)
			})
		},
	}
	return c
}
