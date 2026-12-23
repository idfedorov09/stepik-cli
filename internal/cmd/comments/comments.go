// Package comments implements the 'stepik comments' command.
package comments

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/humanize"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	commentsLong = templates.LongDesc(`
		Верхнеуровневые комментарии под шагом: обсуждение, подсказки и разборы.
		Удалённые комментарии пропускаются; --replies подгружает и ответы.`)

	commentsExample = templates.Examples(`
		# Первые 15 комментариев к шагу
		stepik comments https://stepik.org/lesson/58852/step/3

		# 50 комментариев с ответами в JSON
		stepik comments 123456 --limit 50 --replies -o json`)
)

// errNoDiscussion is returned for steps without a discussion thread.
var errNoDiscussion = errors.New("у шага нет обсуждения")

// Comment is a comment in the output.
type Comment struct {
	ID         int       `json:"id"`
	Author     string    `json:"author"`
	AuthorID   int       `json:"author_id"`
	Role       string    `json:"role,omitempty"`
	Time       string    `json:"time"`
	Text       string    `json:"text_markdown"`
	ReplyCount int       `json:"reply_count"`
	Pinned     bool      `json:"pinned,omitempty"`
	StaffReply bool      `json:"staff_replied,omitempty"`
	Replies    []Comment `json:"replies,omitempty"`
}

// Options holds the parameters of 'stepik comments'.
type Options struct {
	Limit   int
	Replies bool

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client

	stepRef string
	// stepID and total describe the fetched discussion for the human printer.
	stepID int
	total  int

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Limit: 15, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdComments returns the 'comments' command.
func NewCmdComments(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "comments <step id|url>",
		Short:   "Комментарии под шагом (обсуждение, подсказки, разборы)",
		Long:    commentsLong,
		Example: commentsExample,
		Args:    cmdutil.ExactArgs(1, "id или ссылка на шаг"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f, args))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().IntVar(&o.Limit, "limit", o.Limit, "сколько верхнеуровневых комментариев")
	cmd.Flags().BoolVar(&o.Replies, "replies", o.Replies, "загрузить и ответы")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete stores the step argument and sets up the client and the printer.
func (o *Options) Complete(f cmdutil.Factory, args []string) error {
	o.stepRef = args[0]
	var err error
	if o.client, err = f.Client(); err != nil {
		return err
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(o.printComments))
	return err
}

// Run fetches the comments of the step and prints them.
func (o *Options) Run(ctx context.Context) error {
	st, err := cmdutil.ResolveStep(ctx, o.client, o.stepRef)
	if err != nil {
		return err
	}
	if st.DiscussionProxy == "" {
		return errNoDiscussion
	}
	dp, err := stepik.Get[stepik.DiscussionProxy](ctx, o.client, st.DiscussionProxy)
	if err != nil {
		return err
	}
	o.stepID, o.total = st.ID, len(dp.Discussions)
	ids := dp.Discussions
	if o.Limit > 0 && len(ids) > o.Limit {
		ids = ids[:o.Limit]
	}
	out, err := o.comments(ctx, ids)
	if err != nil {
		return err
	}
	return o.printer.PrintObj(out, o.Out)
}

// comments fetches the top-level comments ids (and their replies if
// requested) and converts them in the order of ids, skipping deleted ones.
func (o *Options) comments(ctx context.Context, ids []int) ([]Comment, error) {
	top, err := stepik.GetMany[stepik.Comment](ctx, o.client, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]stepik.Comment, len(top))
	var replyIDs []int
	for _, c := range top {
		byID[c.ID] = c
		replyIDs = append(replyIDs, c.Replies...)
	}
	if o.Replies && len(replyIDs) > 0 {
		replies, err := stepik.GetMany[stepik.Comment](ctx, o.client, replyIDs)
		if err != nil {
			return nil, err
		}
		for _, r := range replies {
			byID[r.ID] = r
		}
	}
	userIDs := make([]int, 0, len(byID))
	for _, c := range byID {
		userIDs = append(userIDs, c.User)
	}
	names := stepik.UserNames(ctx, o.client, userIDs)

	out := []Comment{}
	for _, id := range ids {
		c, ok := byID[id]
		if !ok || c.IsDeleted {
			continue
		}
		co := newComment(c, names)
		if o.Replies {
			for _, rid := range c.Replies {
				if r, ok := byID[rid]; ok && !r.IsDeleted {
					co.Replies = append(co.Replies, newComment(r, names))
				}
			}
		}
		out = append(out, co)
	}
	return out, nil
}

func newComment(c stepik.Comment, names map[int]string) Comment {
	return Comment{
		ID: c.ID, Author: names[c.User], AuthorID: c.User, Role: c.UserRole, Time: c.Time,
		Text: htmlmd.Convert(c.Text), ReplyCount: c.ReplyCount, Pinned: c.IsPinned, StaffReply: c.IsStaffReplied,
	}
}

func (o *Options) printComments(cs []Comment, w io.Writer) error {
	fmt.Fprintf(w, "Комментарии к шагу %d (показано %d из %d)\n", o.stepID, len(cs), o.total)
	for _, c := range cs {
		printComment(w, c, "")
		for _, r := range c.Replies {
			printComment(w, r, "    ↳ ")
		}
	}
	return nil
}

func printComment(w io.Writer, c Comment, prefix string) {
	role := ""
	if c.Role != "" && c.Role != "student" {
		role = " [" + c.Role + "]"
	}
	fmt.Fprintf(w, "\n%s#%d %s%s, %s (ответов: %d)\n", prefix, c.ID, c.Author, role, humanize.Time(c.Time), c.ReplyCount)
	pad := strings.Repeat(" ", len(prefix))
	for _, line := range strings.Split(c.Text, "\n") {
		fmt.Fprintf(w, "%s%s\n", pad, line)
	}
}
