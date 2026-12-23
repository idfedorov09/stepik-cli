// Package info implements the 'stepik info' command.
package info

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	infoLong = templates.LongDesc(`
		Описание курса из каталога: авторы, рейтинг, число слушателей, нагрузка,
		цена, пороги сертификата, для кого курс, требования и полное описание.
		Вход не обязателен.`)

	infoExample = templates.Examples(`
		# Описание курса
		stepik info 58852

		# Описание по ссылке в JSON
		stepik info https://stepik.org/course/58852/promo -o json`)
)

// CourseInfo is the catalog description of a course.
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
	Lessons        int      `json:"lessons"`
	CertRegular    *float64 `json:"certificate_regular_points,omitempty"`
	CertDistinct   *float64 `json:"certificate_distinction_points,omitempty"`
}

// Options holds the parameters of 'stepik info'.
type Options struct {
	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	courseID int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdInfo returns the 'info' command.
func NewCmdInfo(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "info <id|url>",
		Short:   "Описание курса: автор, рейтинг, требования, цена",
		Long:    infoLong,
		Example: infoExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete resolves the course argument, the client and the printer.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printInfo))
	return err
}

// Run fetches and prints the course description.
func (o *Options) Run(ctx context.Context) error {
	c, err := stepik.Get[stepik.Course](ctx, o.client, o.courseID)
	if err != nil {
		return err
	}
	ci := newCourseInfo(c)
	o.addRating(ctx, c, &ci)
	o.addAuthors(ctx, c, &ci)
	return o.printer.PrintObj(ci, o.Out)
}

func newCourseInfo(c *stepik.Course) CourseInfo {
	return CourseInfo{
		ID: c.ID, Title: c.Title, URL: stepik.CourseURL(c.ID), Summary: c.Summary,
		Description:    htmlmd.Convert(c.Description),
		Requirements:   htmlmd.Convert(c.Requirements),
		TargetAudience: htmlmd.Convert(c.TargetAudience),
		Workload:       c.Workload, Language: c.Language, Difficulty: c.Difficulty,
		Learners: c.LearnersCount, Paid: c.IsPaid, Price: c.Price, Enrolled: c.Enrolled(),
		Sections: len(c.Sections), Lessons: c.TotalUnits,
		CertRegular: floatPtr(c.CertificateRegular), CertDistinct: floatPtr(c.CertificateDistinction),
	}
}

func floatPtr(n *stepik.Number) *float64 {
	if n == nil {
		return nil
	}
	v := float64(*n)
	return &v
}

// addRating fills in the rating. It is best effort: failures leave it empty.
func (o *Options) addRating(ctx context.Context, c *stepik.Course, ci *CourseInfo) {
	if c.ReviewSummary == 0 {
		return
	}
	if rs, err := stepik.Get[stepik.CourseReviewSummary](ctx, o.client, c.ReviewSummary); err == nil {
		ci.Rating, ci.RatingCount = rs.Average, rs.Count
	}
}

// addAuthors fills in author names in the course order. It is best effort.
func (o *Options) addAuthors(ctx context.Context, c *stepik.Course, ci *CourseInfo) {
	if len(c.Authors) == 0 {
		return
	}
	names := stepik.UserNames(ctx, o.client, c.Authors)
	for _, id := range c.Authors {
		if name, ok := names[id]; ok {
			ci.Authors = append(ci.Authors, name)
		}
	}
}

func printInfo(ci CourseInfo, w io.Writer) error {
	fmt.Fprintf(w, "%s (id %d)\n%s\n\n", ci.Title, ci.ID, ci.URL)
	fmt.Fprintf(w, "%s\n\n", ci.Summary)
	fmt.Fprintf(w, "Авторы: %s\n", strings.Join(ci.Authors, ", "))
	fmt.Fprintf(w, "Язык: %s | Слушателей: %d | Рейтинг: %.2f (%d)\n", ci.Language, ci.Learners, ci.Rating, ci.RatingCount)
	fmt.Fprintf(w, "Разделов: %d | Уроков: %d | Нагрузка: %s | Платный: %v\n", ci.Sections, ci.Lessons, ci.Workload, ci.Paid)
	if ci.CertRegular != nil {
		fmt.Fprintf(w, "Сертификат: от %.0f баллов\n", *ci.CertRegular)
	}
	fmt.Fprintf(w, "Вы записаны: %v\n", ci.Enrolled)
	printSection(w, "Для кого", ci.TargetAudience)
	printSection(w, "Требования", ci.Requirements)
	printSection(w, "Описание", ci.Description)
	return nil
}

func printSection(w io.Writer, title, body string) {
	if body != "" {
		fmt.Fprintf(w, "\n%s:\n%s\n", title, body)
	}
}
