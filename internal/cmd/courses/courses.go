// Package courses implements the 'stepik courses' command.
package courses

import (
	"context"
	"fmt"
	"io"
	"sort"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	coursesLong = templates.LongDesc(`
		Список курсов, на которые вы записаны, с прогрессом: пройденные шаги, баллы,
		процент, сколько баллов осталось до сертификата и время последнего просмотра.
		Курсы отсортированы по последнему просмотру.`)

	coursesExample = templates.Examples(`
		# Активные курсы
		stepik courses

		# Избранные курсы в JSON
		stepik courses --favorite -o json

		# Все курсы, включая архивные и без записи
		stepik courses --all`)
)

// Row is one course in the output.
type Row struct {
	ID                  int      `json:"id"`
	Title               string   `json:"title"`
	URL                 string   `json:"url"`
	Enrolled            bool     `json:"enrolled"`
	Favorite            bool     `json:"favorite"`
	Archived            bool     `json:"archived"`
	StepsPassed         int      `json:"steps_passed"`
	StepsTotal          int      `json:"steps_total"`
	Score               float64  `json:"score"`
	Cost                float64  `json:"cost"`
	Percent             float64  `json:"percent"`
	LastViewed          string   `json:"last_viewed,omitempty"`
	PointsToCertificate *float64 `json:"points_to_certificate,omitempty"`
	PointsToDistinction *float64 `json:"points_to_distinction,omitempty"`
}

// Options holds the parameters of 'stepik courses'.
type Options struct {
	All      bool
	Archived bool
	Favorite bool

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdCourses returns the 'courses' command.
func NewCmdCourses(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "courses",
		Short:   "Мои курсы с прогрессом",
		Long:    coursesLong,
		Example: coursesExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().BoolVar(&o.All, "all", o.All, "включая архивные курсы и курсы без записи")
	cmd.Flags().BoolVar(&o.Archived, "archived", o.Archived, "показать только архивные")
	cmd.Flags().BoolVar(&o.Favorite, "favorite", o.Favorite, "показать только избранные")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory and flags.
func (o *Options) Complete(f cmdutil.Factory) error {
	var err error
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printRows))
	return err
}

// Validate checks that the options are consistent.
func (o *Options) Validate(cmd *cobra.Command) error {
	if o.All && o.Archived {
		return cmdutil.UsageErrorf(cmd, "--all и --archived несовместимы")
	}
	return nil
}

// Run lists the courses.
func (o *Options) Run(ctx context.Context) error {
	rows, err := o.rows(ctx)
	if err != nil {
		return err
	}
	return o.printer.PrintObj(rows, o.Out)
}

func (o *Options) rows(ctx context.Context) ([]Row, error) {
	userCourses, err := stepik.List[stepik.UserCourse](ctx, o.client, nil, 0)
	if err != nil {
		return nil, err
	}
	byCourse := make(map[int]stepik.UserCourse, len(userCourses))
	ids := make([]int, 0, len(userCourses))
	for _, uc := range userCourses {
		byCourse[uc.Course] = uc
		ids = append(ids, uc.Course)
	}
	courses, err := stepik.GetMany[stepik.Course](ctx, o.client, ids)
	if err != nil {
		return nil, err
	}
	progressIDs := make([]string, 0, len(courses))
	for _, c := range courses {
		progressIDs = append(progressIDs, c.Progress)
	}
	progress, err := stepik.Progresses(ctx, o.client, progressIDs)
	if err != nil {
		return nil, err
	}

	rows := []Row{}
	for _, c := range courses {
		uc := byCourse[c.ID]
		if !o.selected(c, uc) {
			continue
		}
		rows = append(rows, newRow(c, uc, progress[c.Progress]))
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].LastViewed > rows[j].LastViewed })
	return rows, nil
}

func (o *Options) selected(c stepik.Course, uc stepik.UserCourse) bool {
	switch {
	case o.Favorite && !uc.IsFavorite:
		return false
	case o.All:
		return true
	case !c.Enrolled():
		return false
	default:
		return uc.IsArchived == o.Archived
	}
}

func newRow(c stepik.Course, uc stepik.UserCourse, p *stepik.Progress) Row {
	r := Row{
		ID:         c.ID,
		Title:      c.Title,
		URL:        stepik.CourseURL(c.ID),
		Enrolled:   c.Enrolled(),
		Favorite:   uc.IsFavorite,
		Archived:   uc.IsArchived,
		LastViewed: uc.LastViewed.String(),
	}
	if p == nil {
		return r
	}
	r.StepsPassed, r.StepsTotal = p.NStepsPassed, p.NSteps
	r.Score, r.Cost = float64(p.Score), float64(p.Cost)
	r.Percent = humanize.Percent(r.Score, r.Cost)
	if p.LastViewed != "" {
		r.LastViewed = p.LastViewed.String()
	}
	r.PointsToCertificate = pointsLeft(c.CertificateRegular, r.Score)
	r.PointsToDistinction = pointsLeft(c.CertificateDistinction, r.Score)
	return r
}

func pointsLeft(threshold *stepik.Number, score float64) *float64 {
	if threshold == nil || *threshold <= 0 {
		return nil
	}
	left := max(0, float64(*threshold)-score)
	return &left
}

func printRows(rows []Row, w io.Writer) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "Курсов не найдено.")
		return err
	}
	tw := printers.GetNewTabWriter(w)
	fmt.Fprintln(tw, "ID\tКУРС\tШАГИ\tБАЛЛЫ\t%\tДО СЕРТ.\tПОСЛЕДНИЙ ПРОСМОТР")
	for _, r := range rows {
		cert := "-"
		if r.PointsToCertificate != nil {
			cert = fmt.Sprintf("%.0f", *r.PointsToCertificate)
		}
		fmt.Fprintf(tw, "%d\t%s\t%d/%d\t%.0f/%.0f\t%.0f%%\t%s\t%s\n",
			r.ID, humanize.Truncate(r.Title, 48), r.StepsPassed, r.StepsTotal,
			r.Score, r.Cost, r.Percent, cert, humanize.Time(r.LastViewed))
	}
	return tw.Flush()
}
