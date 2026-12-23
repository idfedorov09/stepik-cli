// Package search implements the 'stepik search' command.
package search

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

// overfetch is how many more search hits are requested when client-side
// filters may drop some of them.
const overfetch = 4

var (
	searchLong = templates.LongDesc(`
		Поиск курсов в каталоге Stepik с числом слушателей, рейтингом и ценой.
		Фильтры --free, --certificate и --lang применяются к найденным курсам.`)

	searchExample = templates.Examples(`
		# Найти курсы по Go
		stepik search golang

		# Бесплатные курсы с сертификатом на русском
		stepik search машинное обучение --free --certificate --lang ru`)
)

// Row is one course in the search results.
type Row struct {
	ID             int     `json:"id"`
	Title          string  `json:"title"`
	URL            string  `json:"url"`
	Language       string  `json:"language"`
	Learners       int     `json:"learners_count"`
	Rating         float64 `json:"rating,omitempty"`
	Reviews        int     `json:"reviews,omitempty"`
	Paid           bool    `json:"is_paid"`
	Price          any     `json:"price,omitempty"`
	HasCertificate bool    `json:"has_certificate"`
	Enrolled       bool    `json:"enrolled"`
	Summary        string  `json:"summary"`
}

// Options holds the parameters of 'stepik search'.
type Options struct {
	Limit       int
	Free        bool
	Certificate bool
	Lang        string

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	query      string

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Limit: 10, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdSearch returns the 'search' command.
func NewCmdSearch(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "search <запрос>",
		Short:   "Поиск курсов в каталоге Stepik",
		Long:    searchLong,
		Example: searchExample,
		Args:    cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Validate(cmd))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().IntVar(&o.Limit, "limit", o.Limit, "максимум курсов")
	cmd.Flags().BoolVar(&o.Free, "free", o.Free, "только бесплатные")
	cmd.Flags().BoolVar(&o.Certificate, "certificate", o.Certificate, "только с сертификатом")
	cmd.Flags().StringVar(&o.Lang, "lang", o.Lang, "язык курса (ru, en, ...)")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory, flags and arguments.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	o.query = strings.Join(args, " ")
	var err error
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printRows))
	return err
}

// Validate checks that the options are consistent.
func (o *Options) Validate(cmd *cobra.Command) error {
	if o.Limit <= 0 {
		return cmdutil.UsageErrorf(cmd, "--limit должен быть положительным")
	}
	return nil
}

// Run searches the catalog.
func (o *Options) Run(ctx context.Context) error {
	ids, err := o.courseIDs(ctx)
	if err != nil {
		return err
	}
	courses, err := stepik.GetMany[stepik.Course](ctx, o.client, ids)
	if err != nil {
		return err
	}
	byID := make(map[int]stepik.Course, len(courses))
	summaryIDs := make([]int, 0, len(courses))
	for _, c := range courses {
		byID[c.ID] = c
		summaryIDs = append(summaryIDs, c.ReviewSummary)
	}
	ratings := o.ratings(ctx, summaryIDs)

	rows := []Row{}
	for _, id := range ids {
		c, ok := byID[id]
		if !ok || !o.matches(c) {
			continue
		}
		rows = append(rows, newRow(c, ratings[id]))
		if len(rows) >= o.Limit {
			break
		}
	}
	return o.printer.PrintObj(rows, o.Out)
}

// courseIDs returns the distinct courses of the search hits in rank order.
func (o *Options) courseIDs(ctx context.Context) ([]int, error) {
	fetch := o.Limit
	if o.Free || o.Certificate || o.Lang != "" {
		fetch *= overfetch
	}
	q := url.Values{"query": {o.query}, "type": {"course"}}
	hits, err := stepik.List[stepik.SearchResult](ctx, o.client, q, fetch)
	if err != nil {
		return nil, err
	}
	var ids []int
	seen := map[int]bool{}
	for _, h := range hits {
		if h.Course != 0 && !seen[h.Course] {
			seen[h.Course] = true
			ids = append(ids, h.Course)
		}
	}
	return ids, nil
}

// ratings returns review summaries indexed by course id. Ratings are
// decorative, so a failure to load them is ignored.
func (o *Options) ratings(ctx context.Context, ids []int) map[int]stepik.CourseReviewSummary {
	m := map[int]stepik.CourseReviewSummary{}
	sums, err := stepik.GetMany[stepik.CourseReviewSummary](ctx, o.client, ids)
	if err != nil {
		return m
	}
	for _, s := range sums {
		m[s.Course] = s
	}
	return m
}

func (o *Options) matches(c stepik.Course) bool {
	switch {
	case o.Free && c.IsPaid:
		return false
	case o.Certificate && !hasCertificate(c):
		return false
	case o.Lang != "" && c.Language != o.Lang:
		return false
	default:
		return true
	}
}

func hasCertificate(c stepik.Course) bool {
	return c.CertificateRegular != nil && *c.CertificateRegular > 0
}

func newRow(c stepik.Course, s stepik.CourseReviewSummary) Row {
	return Row{
		ID:             c.ID,
		Title:          c.Title,
		URL:            stepik.CourseURL(c.ID),
		Language:       c.Language,
		Learners:       c.LearnersCount,
		Rating:         s.Average,
		Reviews:        s.Count,
		Paid:           c.IsPaid,
		Price:          c.Price,
		HasCertificate: hasCertificate(c),
		Enrolled:       c.Enrolled(),
		Summary:        humanize.Truncate(c.Summary, 200),
	}
}

func printRows(rows []Row, w io.Writer) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "Курсов не найдено.")
		return err
	}
	tw := printers.GetNewTabWriter(w)
	fmt.Fprintln(tw, "ID\tКУРС\tЯЗЫК\tСЛУШАТЕЛИ\tРЕЙТИНГ\tЦЕНА\tЗАПИСАН")
	for _, r := range rows {
		price := "бесплатно"
		if r.Paid {
			price = fmt.Sprint(r.Price)
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%.2f (%d)\t%s\t%v\n", r.ID, humanize.Truncate(r.Title, 50),
			r.Language, r.Learners, r.Rating, r.Reviews, price, r.Enrolled)
	}
	return tw.Flush()
}
