// Package cmd assembles the stepik command tree.
package cmd

import (
	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/cmd/activity"
	"github.com/idfedorov09/stepik-cli/internal/cmd/auth"
	"github.com/idfedorov09/stepik-cli/internal/cmd/certificates"
	"github.com/idfedorov09/stepik-cli/internal/cmd/comments"
	"github.com/idfedorov09/stepik-cli/internal/cmd/course"
	"github.com/idfedorov09/stepik-cli/internal/cmd/courses"
	"github.com/idfedorov09/stepik-cli/internal/cmd/download"
	"github.com/idfedorov09/stepik-cli/internal/cmd/export"
	"github.com/idfedorov09/stepik-cli/internal/cmd/grades"
	"github.com/idfedorov09/stepik-cli/internal/cmd/info"
	"github.com/idfedorov09/stepik-cli/internal/cmd/lesson"
	"github.com/idfedorov09/stepik-cli/internal/cmd/me"
	"github.com/idfedorov09/stepik-cli/internal/cmd/next"
	"github.com/idfedorov09/stepik-cli/internal/cmd/notifications"
	"github.com/idfedorov09/stepik-cli/internal/cmd/reviews"
	"github.com/idfedorov09/stepik-cli/internal/cmd/search"
	"github.com/idfedorov09/stepik-cli/internal/cmd/skill"
	"github.com/idfedorov09/stepik-cli/internal/cmd/step"
	"github.com/idfedorov09/stepik-cli/internal/cmd/submission"
	"github.com/idfedorov09/stepik-cli/internal/cmd/submissions"
	"github.com/idfedorov09/stepik-cli/internal/cmd/subtitles"
	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/cmd/version"
	"github.com/idfedorov09/stepik-cli/internal/cmd/whoami"
	"github.com/idfedorov09/stepik-cli/internal/cmd/wishlist"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
	ver "github.com/idfedorov09/stepik-cli/internal/version"
)

var rootLong = templates.LongDesc(`
	stepik — read-only CLI для Stepik.org.

	Показывает курсы, прогресс, уроки, шаги, ваши решения, комментарии, оценки и т.д.
	Ничего не отправляет на платформу: решения, записи на курсы и отметки о просмотре
	намеренно не поддерживаются, чтобы агент мог только наблюдать.

	Везде, где нужен курс, урок или шаг, можно передать id или ссылку из браузера.
	Для машинночитаемого вывода используйте -o json (или STEPIK_OUTPUT=json).`)

// commandGroup is a titled set of subcommands shown together in help.
type commandGroup struct {
	id       string
	title    string
	commands []*cobra.Command
}

// NewDefaultStepikCommand returns the root command bound to the process
// standard streams.
func NewDefaultStepikCommand() *cobra.Command {
	return NewStepikCommand(iostreams.System())
}

// NewStepikCommand returns the root command with all subcommands.
func NewStepikCommand(streams iostreams.IOStreams) *cobra.Command {
	cmds := &cobra.Command{
		Use:           "stepik",
		Short:         "Read-only CLI для Stepik: прогресс, курсы, решения — для людей и ИИ-агентов",
		Long:          rootLong,
		Version:       ver.Get().GitVersion,
		SilenceUsage:  true,
		SilenceErrors: true,
		Run:           runHelp,
	}
	cmds.SetIn(streams.In)
	cmds.SetOut(streams.Out)
	cmds.SetErr(streams.ErrOut)

	configFlags := cmdutil.NewConfigFlags()
	configFlags.AddFlags(cmds.PersistentFlags())
	f := cmdutil.NewFactory(configFlags)

	groups := []commandGroup{
		{
			id:    "learning",
			title: "Моё обучение:",
			commands: []*cobra.Command{
				courses.NewCmdCourses(f, streams),
				course.NewCmdCourse(f, streams),
				next.NewCmdNext(f, streams),
				activity.NewCmdActivity(f, streams),
				grades.NewCmdGrades(f, streams),
				certificates.NewCmdCertificates(f, streams),
			},
		},
		{
			id:    "content",
			title: "Материалы курсов:",
			commands: []*cobra.Command{
				info.NewCmdInfo(f, streams),
				lesson.NewCmdLesson(f, streams),
				step.NewCmdStep(f, streams),
				subtitles.NewCmdSubtitles(f, streams),
				comments.NewCmdComments(f, streams),
				download.NewCmdDownload(f, streams),
			},
		},
		{
			id:    "solutions",
			title: "Мои решения:",
			commands: []*cobra.Command{
				submissions.NewCmdSubmissions(f, streams),
				submission.NewCmdSubmission(f, streams),
				export.NewCmdExport(f, streams),
			},
		},
		{
			id:    "catalog",
			title: "Каталог:",
			commands: []*cobra.Command{
				search.NewCmdSearch(f, streams),
				reviews.NewCmdReviews(f, streams),
				wishlist.NewCmdWishlist(f, streams),
			},
		},
		{
			id:    "account",
			title: "Аккаунт:",
			commands: []*cobra.Command{
				auth.NewCmdAuth(f, streams),
				whoami.NewCmdWhoami(f, streams),
				me.NewCmdMe(f, streams),
				notifications.NewCmdNotifications(f, streams),
			},
		},
	}
	for _, g := range groups {
		cmds.AddGroup(&cobra.Group{ID: g.id, Title: g.title})
		for _, c := range g.commands {
			c.GroupID = g.id
			cmds.AddCommand(c)
		}
	}
	cmds.AddCommand(
		skill.NewCmdSkill(f, streams),
		version.NewCmdVersion(f, streams),
	)
	return cmds
}

func runHelp(cmd *cobra.Command, _ []string) {
	cmdutil.CheckErr(cmd.Help())
}
