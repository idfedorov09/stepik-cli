package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/skills"
)

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}_.-]+`)

func slug(s string, n int) string {
	s = strings.Trim(unsafeName.ReplaceAllString(strings.TrimSpace(s), "_"), "_.")
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	if len(r) == 0 {
		return "untitled"
	}
	return string(r)
}

var langExt = map[string]string{
	"python": "py", "python3": "py", "pypy3": "py", "go": "go", "java": "java", "java8": "java", "java11": "java", "java17": "java", "java21": "java",
	"c": "c", "c++": "cpp", "c++11": "cpp", "c++14": "cpp", "c++17": "cpp", "c++20": "cpp", "c#": "cs", "mono c#": "cs",
	"javascript": "js", "node.js": "js", "kotlin": "kt", "rust": "rs", "haskell": "hs", "ruby": "rb", "php": "php", "scala": "scala",
	"swift": "swift", "r": "r", "sql": "sql", "mysql": "sql", "postgresql": "sql", "sqlite": "sql", "pascalabc": "pas", "free pascal": "pas",
	"bash": "sh", "shell": "sh", "asm32": "asm", "asm64": "asm", "perl": "pl", "julia": "jl", "dart": "dart", "typescript": "ts",
}

func extFor(lang string) string {
	l := strings.ToLower(lang)
	if e, ok := langExt[l]; ok {
		return e
	}
	for k, e := range langExt {
		if strings.HasPrefix(l, k) {
			return e
		}
	}
	return "txt"
}

func newExportCmd() *cobra.Command {
	var dir string
	var workers int
	c := &cobra.Command{
		Use:   "export <course id|url>",
		Short: "Выгрузить мои верные решения курса в папки (для grep, git, портфолио)",
		Long: `Сохраняет структуру курса на диск:

  <dir>/README.md                         программа курса
  <dir>/01_Раздел/02_Урок/step_5_<id>.md  условие шага
  <dir>/01_Раздел/02_Урок/step_5_<id>.py  последнее верное решение (код)
  <dir>/.../step_3_<id>.answer.json       последний верный ответ (не-код задачи)

Только читает данные с Stepik, ничего не отправляет.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := resolve.Course(args[0])
			if err != nil {
				return err
			}
			uid, err := app.UserID(ctx)
			if err != nil {
				return err
			}
			t, err := loadTree(ctx, id, true)
			if err != nil {
				return err
			}
			if dir == "" {
				dir = fmt.Sprintf("stepik-course-%d", id)
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			// README с программой
			var readme strings.Builder
			fmt.Fprintf(&readme, "# %s\n\n%s\n", t.Course.Title, courseURL(id))

			type job struct {
				path string
				st   api.Step
			}
			var jobs []job
			for si, s := range t.Sections {
				fmt.Fprintf(&readme, "\n## %d. %s\n", s.Sec.Position, s.Sec.Title)
				for li, l := range s.Lessons {
					fmt.Fprintf(&readme, "- %s (lesson %d)\n", l.Lesson.Title, l.Lesson.ID)
					p := filepath.Join(dir, fmt.Sprintf("%02d_%s", si+1, slug(s.Sec.Title, 50)), fmt.Sprintf("%02d_%s", li+1, slug(l.Lesson.Title, 50)))
					for _, st := range l.Steps {
						if st.Step.IsQuiz() {
							jobs = append(jobs, job{p, st.Step})
						}
					}
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme.String()), 0o644); err != nil {
				return err
			}

			var saved, skipped atomic.Int32
			err = api.ForEach(ctx, workers, len(jobs), func(ctx context.Context, i int) error {
				j := jobs[i]
				subs, err := listSubs(ctx, uid, j.st.ID, "correct", 1)
				if err != nil {
					return err
				}
				if len(subs) == 0 {
					skipped.Add(1)
					return nil
				}
				if err := os.MkdirAll(j.path, 0o755); err != nil {
					return err
				}
				base := filepath.Join(j.path, fmt.Sprintf("step_%d_%d", j.st.Position, j.st.ID))
				md := fmt.Sprintf("# Шаг %d.%d (%s)\n\n%s\n\n%s\n", j.st.Lesson, j.st.Position, j.st.Block.Name, stepURL(j.st.Lesson, j.st.Position), htmlmd.Convert(j.st.Block.Text))
				if err := os.WriteFile(base+".md", []byte(md), 0o644); err != nil {
					return err
				}
				var cr api.CodeReply
				if json.Unmarshal(subs[0].Reply, &cr) == nil && cr.Code != "" {
					err = os.WriteFile(base+"."+extFor(cr.Language), []byte(cr.Code), 0o644)
				} else {
					err = os.WriteFile(base+".answer.json", subs[0].Reply, 0o644)
				}
				if err == nil {
					saved.Add(1)
				}
				return err
			})
			if err != nil {
				return err
			}
			res := map[string]any{"dir": dir, "solutions_saved": saved.Load(), "quiz_steps_without_correct_solution": skipped.Load()}
			return app.emit(res, func(w io.Writer) {
				fmt.Fprintf(w, "Готово: %s\nСохранено решений: %d, задач без верного решения: %d\n", dir, saved.Load(), skipped.Load())
			})
		},
	}
	c.Flags().StringVar(&dir, "dir", "", "куда выгружать (по умолчанию ./stepik-course-<id>)")
	c.Flags().IntVar(&workers, "workers", 4, "параллельных запросов")
	return c
}

// ---------- skill ----------

func newSkillCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "skill",
		Short: "Напечатать SKILL.md — инструкцию для ИИ-агента по работе с этим CLI",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Print(skills.Stepik)
		},
	}
	var dir string
	install := &cobra.Command{
		Use:   "install",
		Short: "Установить skill в каталог навыков агента (<dir>/stepik/SKILL.md)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if dir == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				dir = filepath.Join(home, ".agents", "skills")
			}
			target := filepath.Join(dir, "stepik")
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			p := filepath.Join(target, "SKILL.md")
			if err := os.WriteFile(p, []byte(skills.Stepik), 0o644); err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "Skill установлен:", p)
			return nil
		},
	}
	install.Flags().StringVar(&dir, "dir", "", "каталог навыков (по умолчанию ~/.agents/skills)")
	c.AddCommand(install)
	return c
}
