package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/auth"
)

// Version выставляется через -ldflags.
var Version = "dev"

// App — общее состояние команд.
type App struct {
	JSON   bool
	client *api.Client
	authed bool
	userID int
}

var app = &App{}

// Execute запускает CLI.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root := newRoot()
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		return 1
	}
	return 0
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "stepik",
		Short: "Read-only CLI для Stepik: прогресс, курсы, решения — для людей и ИИ-агентов",
		Long: `stepik — read-only CLI для Stepik.org.

Показывает курсы, прогресс, уроки, шаги, ваши решения, комментарии, оценки и т.д.
Ничего не отправляет на платформу: решения, записи на курсы и отметки о просмотре
намеренно не поддерживаются, чтобы агент мог только наблюдать.

Везде, где нужен курс/урок/шаг, можно передать id или ссылку из браузера.
Добавьте --json (или STEPIK_OUTPUT=json) для машинночитаемого вывода.`,
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().BoolVar(&app.JSON, "json", strings.EqualFold(os.Getenv("STEPIK_OUTPUT"), "json"), "вывод в JSON")
	root.AddCommand(
		newAuthCmd(), newWhoamiCmd(), newMeCmd(), newActivityCmd(),
		newCoursesCmd(), newCourseCmd(), newInfoCmd(), newNextCmd(),
		newLessonCmd(), newStepCmd(), newSubtitlesCmd(),
		newSubmissionsCmd(), newSubmissionCmd(),
		newCommentsCmd(),
		newSearchCmd(), newReviewsCmd(), newWishlistCmd(),
		newNotificationsCmd(), newGradesCmd(), newCertificatesCmd(),
		newExportCmd(), newDownloadCmd(), newSkillCmd(),
	)
	return root
}

// Client лениво создаёт API-клиент (с токеном, если пользователь вошёл).
func (a *App) Client() *api.Client {
	if a.client == nil {
		if sess, err := auth.LoadSession(); err == nil {
			a.client = api.New(sess)
			a.authed = true
		} else {
			a.client = api.New(nil)
		}
	}
	return a.client
}

// NeedAuth проверяет, что пользователь вошёл.
func (a *App) NeedAuth() error {
	a.Client()
	if !a.authed {
		return auth.ErrNotLoggedIn
	}
	return nil
}

// UserID возвращает id текущего пользователя (через /api/stepics/1).
func (a *App) UserID(ctx context.Context) (int, error) {
	if a.userID != 0 {
		return a.userID, nil
	}
	if err := a.NeedAuth(); err != nil {
		return 0, err
	}
	s, err := api.One[api.Stepics](ctx, a.Client(), "stepics", 1)
	if err != nil {
		return 0, err
	}
	if s.User == 0 {
		return 0, errors.New("API вернул гостевого пользователя: токен недействителен, выполните `stepik auth login`")
	}
	a.userID = s.User
	return a.userID, nil
}

// emit печатает v как JSON (--json) или вызывает human для текстового вида.
func (a *App) emit(v any, human func(w io.Writer)) error {
	if a.JSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(v)
	}
	human(os.Stdout)
	return nil
}

// ---- форматирование ----

func fmtTime(s string) string {
	if s == "" {
		return "-"
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Local().Format("2006-01-02 15:04")
		}
	}
	return s
}

func trunc(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func pct(score, cost float64) float64 {
	if cost <= 0 {
		return 0
	}
	return float64(int(score/cost*1000+0.5)) / 10
}

func courseURL(id int) string { return fmt.Sprintf("https://stepik.org/course/%d", id) }
func stepURL(lesson, pos int) string {
	return fmt.Sprintf("https://stepik.org/lesson/%d/step/%d", lesson, pos)
}
