// Package reviews implements the 'stepik reviews' command.
package reviews

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	reviewsLong = templates.LongDesc(`
		Отзывы студентов о курсе: оценка, автор, дата, текст и ответ автора курса,
		а также средний рейтинг и распределение оценок.`)

	reviewsExample = templates.Examples(`
		# Последние отзывы о курсе
		stepik reviews https://stepik.org/course/58852

		# Только отрицательные отзывы
		stepik reviews 58852 --score 1 --limit 30`)
)

// Review is one course review in the output.
type Review struct {
	ID     int    `json:"id"`
	Author string `json:"author"`
	Score  int    `json:"score"`
	Date   string `json:"date"`
	Text   string `json:"text"`
	Reply  string `json:"author_reply,omitempty"`
}

// Result is the output of 'stepik reviews'.
type Result struct {
	// Summary is nil when the course has no rating summary.
	Summary *stepik.CourseReviewSummary `json:"summary"`
	Reviews []Review                    `json:"reviews"`
}

// Options holds the parameters of 'stepik reviews'.
type Options struct {
	Limit int
	Score int

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	courseID   int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Limit: 10, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdReviews returns the 'reviews' command.
func NewCmdReviews(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "reviews <course id|url>",
		Short:   "Отзывы студентов о курсе и распределение оценок",
		Long:    reviewsLong,
		Example: reviewsExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на курс"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().IntVar(&o.Limit, "limit", o.Limit, "максимум отзывов")
	cmd.Flags().IntVar(&o.Score, "score", o.Score, "только отзывы с этой оценкой (1-5)")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	var err error
	if o.courseID, err = resolve.Course(args[0]); err != nil {
		return err
	}
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printResult))
	return err
}

// Validate checks that the options are consistent.
func (o *Options) Validate(cmd *cobra.Command) error {
	if o.Score < 0 || o.Score > 5 {
		return cmdutil.UsageErrorf(cmd, "--score должен быть от 1 до 5")
	}
	return nil
}

// Run lists the reviews of the course.
func (o *Options) Run(ctx context.Context) error {
	course := strconv.Itoa(o.courseID)
	q := url.Values{"course": {course}}
	if o.Score > 0 {
		q.Set("score", strconv.Itoa(o.Score))
	}
	reviews, err := stepik.List[stepik.CourseReview](ctx, o.client, q, o.Limit)
	if err != nil {
		return err
	}
	userIDs := make([]int, 0, len(reviews))
	for _, r := range reviews {
		userIDs = append(userIDs, r.User)
	}
	names := stepik.UserNames(ctx, o.client, userIDs)

	res := Result{Reviews: make([]Review, 0, len(reviews))}
	for _, r := range reviews {
		res.Reviews = append(res.Reviews, Review{
			ID:     r.ID,
			Author: names[r.User],
			Score:  r.Score,
			Date:   r.CreateDate,
			Text:   htmlmd.Convert(r.Text),
			Reply:  htmlmd.Convert(r.ReplyText),
		})
	}
	// The summary is optional context: a failure to load it is not fatal.
	sums, err := stepik.List[stepik.CourseReviewSummary](ctx, o.client, url.Values{"course": {course}}, 1)
	if err == nil && len(sums) > 0 {
		res.Summary = &sums[0]
	}
	return o.printer.PrintObj(res, o.Out)
}

func printResult(res Result, w io.Writer) error {
	if s := res.Summary; s != nil {
		fmt.Fprintf(w, "Рейтинг %.2f из 5 (%d отзывов). Распределение 1★..5★: %v\n", s.Average, s.Count, s.Distribution)
	}
	if len(res.Reviews) == 0 {
		_, err := fmt.Fprintln(w, "Отзывов нет.")
		return err
	}
	for _, r := range res.Reviews {
		fmt.Fprintf(w, "\n★%d  %s, %s\n%s\n", r.Score, r.Author, humanize.Time(r.Date), r.Text)
		if r.Reply != "" {
			fmt.Fprintf(w, "  ↳ ответ автора: %s\n", r.Reply)
		}
	}
	return nil
}
