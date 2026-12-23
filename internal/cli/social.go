package cli

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
)

func userNames(ctx context.Context, ids []int) map[int]string {
	m := map[int]string{}
	seen := map[int]bool{}
	var uniq []int
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if us, err := api.ByIDs[api.User](ctx, app.Client(), "users", api.IntIDs(uniq)); err == nil {
		for _, u := range us {
			m[u.ID] = u.FullName
		}
	}
	return m
}

// ---------- comments ----------

type CommentOut struct {
	ID         int          `json:"id"`
	Author     string       `json:"author"`
	AuthorID   int          `json:"author_id"`
	Role       string       `json:"role,omitempty"`
	Time       string       `json:"time"`
	Text       string       `json:"text_markdown"`
	ReplyCount int          `json:"reply_count"`
	Pinned     bool         `json:"pinned,omitempty"`
	StaffReply bool         `json:"staff_replied,omitempty"`
	Replies    []CommentOut `json:"replies,omitempty"`
}

func newCommentsCmd() *cobra.Command {
	var limit int
	var replies bool
	c := &cobra.Command{
		Use:   "comments <step id|url>",
		Short: "Комментарии под шагом (обсуждение, подсказки, разборы)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			st, err := resolveStep(ctx, args[0])
			if err != nil {
				return err
			}
			if st.DiscussionProxy == "" {
				return fmt.Errorf("у шага нет обсуждения")
			}
			cl := app.Client()
			dp, err := api.One[api.DiscussionProxy](ctx, cl, "discussion-proxies", st.DiscussionProxy)
			if err != nil {
				return err
			}
			ids := dp.Discussions
			if limit > 0 && len(ids) > limit {
				ids = ids[:limit]
			}
			cs, err := api.ByIDs[api.Comment](ctx, cl, "comments", api.IntIDs(ids))
			if err != nil {
				return err
			}
			byID := map[int]api.Comment{}
			var uids, rids []int
			for _, c := range cs {
				byID[c.ID] = c
				uids = append(uids, c.User)
				rids = append(rids, c.Replies...)
			}
			var rs []api.Comment
			if replies && len(rids) > 0 {
				rs, err = api.ByIDs[api.Comment](ctx, cl, "comments", api.IntIDs(rids))
				if err != nil {
					return err
				}
				for _, r := range rs {
					byID[r.ID] = r
					uids = append(uids, r.User)
				}
			}
			names := userNames(ctx, uids)
			conv := func(c api.Comment) CommentOut {
				return CommentOut{ID: c.ID, Author: names[c.User], AuthorID: c.User, Role: c.UserRole, Time: c.Time,
					Text: htmlmd.Convert(c.Text), ReplyCount: c.ReplyCount, Pinned: c.IsPinned, StaffReply: c.IsStaffReplied}
			}
			var out []CommentOut
			for _, id := range ids {
				c, ok := byID[id]
				if !ok || c.IsDeleted {
					continue
				}
				co := conv(c)
				if replies {
					for _, rid := range c.Replies {
						if r, ok := byID[rid]; ok && !r.IsDeleted {
							co.Replies = append(co.Replies, conv(r))
						}
					}
				}
				out = append(out, co)
			}
			return app.emit(out, func(w io.Writer) {
				fmt.Fprintf(w, "Комментарии к шагу %d (показано %d из %d)\n", st.ID, len(out), len(dp.Discussions))
				for _, c := range out {
					printComment(w, c, "")
					for _, r := range c.Replies {
						printComment(w, r, "    ↳ ")
					}
				}
			})
		},
	}
	c.Flags().IntVar(&limit, "limit", 15, "сколько верхнеуровневых комментариев")
	c.Flags().BoolVar(&replies, "replies", false, "загрузить и ответы")
	return c
}

func printComment(w io.Writer, c CommentOut, pre string) {
	role := ""
	if c.Role != "" && c.Role != "student" {
		role = " [" + c.Role + "]"
	}
	fmt.Fprintf(w, "\n%s#%d %s%s, %s (ответов: %d)\n", pre, c.ID, c.Author, role, fmtTime(c.Time), c.ReplyCount)
	for _, l := range strings.Split(c.Text, "\n") {
		fmt.Fprintf(w, "%s%s\n", strings.Repeat(" ", len(pre)), l)
	}
}

// ---------- search ----------

type SearchRow struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	URL      string  `json:"url"`
	Language string  `json:"language"`
	Learners int     `json:"learners_count"`
	Rating   float64 `json:"rating,omitempty"`
	Reviews  int     `json:"reviews,omitempty"`
	Paid     bool    `json:"is_paid"`
	Price    any     `json:"price,omitempty"`
	Cert     bool    `json:"has_certificate"`
	Enrolled bool    `json:"enrolled"`
	Summary  string  `json:"summary"`
}

func newSearchCmd() *cobra.Command {
	var limit int
	var free, cert bool
	var lang string
	c := &cobra.Command{
		Use:   "search <запрос>",
		Short: "Поиск курсов в каталоге Stepik",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl := app.Client()
			q := url.Values{"query": {strings.Join(args, " ")}, "type": {"course"}}
			fetch := limit
			if free || cert || lang != "" {
				fetch = limit * 4
			}
			rs, err := api.List[api.SearchResult](ctx, cl, "search-results", q, fetch)
			if err != nil {
				return err
			}
			var ids []int
			seen := map[int]bool{}
			for _, r := range rs {
				if r.Course != 0 && !seen[r.Course] {
					seen[r.Course] = true
					ids = append(ids, r.Course)
				}
			}
			cs, err := api.ByIDs[api.Course](ctx, cl, "courses", api.IntIDs(ids))
			if err != nil {
				return err
			}
			cBy := map[int]api.Course{}
			var sids []string
			for _, c := range cs {
				cBy[c.ID] = c
				if c.ReviewSummary != 0 {
					sids = append(sids, strconv.Itoa(c.ReviewSummary))
				}
			}
			sums, _ := api.ByIDs[api.ReviewSummary](ctx, cl, "course-review-summaries", sids)
			sBy := map[int]api.ReviewSummary{}
			for _, s := range sums {
				sBy[s.Course] = s
			}
			var rows []SearchRow
			for _, id := range ids {
				c, ok := cBy[id]
				if !ok {
					continue
				}
				hasCert := c.CertificateRegular != nil && *c.CertificateRegular > 0
				if (free && c.IsPaid) || (cert && !hasCert) || (lang != "" && c.Language != lang) {
					continue
				}
				rows = append(rows, SearchRow{ID: c.ID, Title: c.Title, URL: courseURL(c.ID), Language: c.Language, Learners: c.LearnersCount,
					Rating: sBy[id].Average, Reviews: sBy[id].Count, Paid: c.IsPaid, Price: c.Price, Cert: hasCert, Enrolled: c.Enrollment != nil, Summary: trunc(c.Summary, 200)})
				if len(rows) >= limit {
					break
				}
			}
			return app.emit(rows, func(w io.Writer) {
				tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tКУРС\tЯЗЫК\tСЛУШАТЕЛИ\tРЕЙТИНГ\tЦЕНА\tЗАПИСАН")
				for _, r := range rows {
					price := "бесплатно"
					if r.Paid {
						price = fmt.Sprint(r.Price)
					}
					fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%.2f (%d)\t%s\t%v\n", r.ID, trunc(r.Title, 50), r.Language, r.Learners, r.Rating, r.Reviews, price, r.Enrolled)
				}
				tw.Flush()
			})
		},
	}
	c.Flags().IntVar(&limit, "limit", 10, "максимум курсов")
	c.Flags().BoolVar(&free, "free", false, "только бесплатные")
	c.Flags().BoolVar(&cert, "certificate", false, "только с сертификатом")
	c.Flags().StringVar(&lang, "lang", "", "язык курса (ru, en, ...)")
	return c
}

// ---------- reviews ----------

type ReviewOut struct {
	ID     int    `json:"id"`
	Author string `json:"author"`
	Score  int    `json:"score"`
	Date   string `json:"date"`
	Text   string `json:"text"`
	Reply  string `json:"author_reply,omitempty"`
}

func newReviewsCmd() *cobra.Command {
	var limit, score int
	c := &cobra.Command{
		Use:   "reviews <course id|url>",
		Short: "Отзывы студентов о курсе и распределение оценок",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := resolve.Course(args[0])
			if err != nil {
				return err
			}
			cl := app.Client()
			q := url.Values{"course": {strconv.Itoa(id)}}
			if score > 0 {
				q.Set("score", strconv.Itoa(score))
			}
			rs, err := api.List[api.CourseReview](ctx, cl, "course-reviews", q, limit)
			if err != nil {
				return err
			}
			var uids []int
			for _, r := range rs {
				uids = append(uids, r.User)
			}
			names := userNames(ctx, uids)
			var rows []ReviewOut
			for _, r := range rs {
				rows = append(rows, ReviewOut{r.ID, names[r.User], r.Score, r.CreateDate, htmlmd.Convert(r.Text), htmlmd.Convert(r.ReplyText)})
			}
			var summary *api.ReviewSummary
			if sums, err := api.List[api.ReviewSummary](ctx, cl, "course-review-summaries", url.Values{"course": {strconv.Itoa(id)}}, 1); err == nil && len(sums) > 0 {
				summary = &sums[0]
			}
			out := map[string]any{"summary": summary, "reviews": rows}
			return app.emit(out, func(w io.Writer) {
				if summary != nil {
					fmt.Fprintf(w, "Рейтинг %.2f из 5 (%d отзывов). Распределение 1★..5★: %v\n", summary.Average, summary.Count, summary.Distribution)
				}
				for _, r := range rows {
					fmt.Fprintf(w, "\n★%d  %s, %s\n%s\n", r.Score, r.Author, fmtTime(r.Date), r.Text)
					if r.Reply != "" {
						fmt.Fprintf(w, "  ↳ ответ автора: %s\n", r.Reply)
					}
				}
			})
		},
	}
	c.Flags().IntVar(&limit, "limit", 10, "максимум отзывов")
	c.Flags().IntVar(&score, "score", 0, "только отзывы с этой оценкой (1-5)")
	return c
}

// ---------- wishlist ----------

func newWishlistCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "wishlist",
		Short: "Мои желаемые курсы",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			uid, err := app.UserID(ctx)
			if err != nil {
				return err
			}
			items, err := api.List[api.WishItem](ctx, app.Client(), "wish-lists", url.Values{"user": {strconv.Itoa(uid)}}, 0)
			if err != nil {
				return err
			}
			var ids []int
			for _, it := range items {
				ids = append(ids, it.Course)
			}
			cs, err := api.ByIDs[api.Course](ctx, app.Client(), "courses", api.IntIDs(ids))
			if err != nil {
				return err
			}
			type row struct {
				ID    int    `json:"id"`
				Title string `json:"title"`
				URL   string `json:"url"`
				Paid  bool   `json:"is_paid"`
			}
			var rows []row
			for _, c := range cs {
				rows = append(rows, row{c.ID, c.Title, courseURL(c.ID), c.IsPaid})
			}
			return app.emit(rows, func(w io.Writer) {
				if len(rows) == 0 {
					fmt.Fprintln(w, "Список желаний пуст.")
				}
				for _, r := range rows {
					fmt.Fprintf(w, "%d  %s  (платный: %v)\n", r.ID, r.Title, r.Paid)
				}
			})
		},
	}
}

// ---------- notifications ----------

func newNotificationsCmd() *cobra.Command {
	var unread bool
	var limit int
	c := &cobra.Command{
		Use:   "notifications",
		Short: "Мои уведомления (ответы на комментарии, анонсы, ревью)",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := app.NeedAuth(); err != nil {
				return err
			}
			q := url.Values{}
			if unread {
				q.Set("is_unread", "true")
			}
			ns, err := api.List[api.Notification](ctx, app.Client(), "notifications", q, limit)
			if err != nil {
				return err
			}
			type row struct {
				ID      int    `json:"id"`
				Unread  bool   `json:"unread"`
				Time    string `json:"time"`
				Type    string `json:"type"`
				Text    string `json:"text"`
				Courses []int  `json:"courses,omitempty"`
			}
			var rows []row
			for _, n := range ns {
				rows = append(rows, row{n.ID, n.IsUnread, n.Time, n.Type, htmlmd.Convert(n.HTMLText), n.Courses})
			}
			return app.emit(rows, func(w io.Writer) {
				for _, r := range rows {
					m := " "
					if r.Unread {
						m = "●"
					}
					fmt.Fprintf(w, "%s %s  %s\n", m, fmtTime(r.Time), trunc(r.Text, 160))
				}
				if len(rows) == 0 {
					fmt.Fprintln(w, "Уведомлений нет.")
				}
			})
		},
	}
	c.Flags().BoolVar(&unread, "unread", false, "только непрочитанные")
	c.Flags().IntVar(&limit, "limit", 20, "максимум уведомлений")
	return c
}

// ---------- grades ----------

func newGradesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "grades <course id|url>",
		Short: "Мои баллы, место в рейтинге курса и статус сертификата",
		Args:  cobra.ExactArgs(1),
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
			gs, err := api.List[api.CourseGrade](ctx, app.Client(), "course-grades", url.Values{"course": {strconv.Itoa(id)}, "user": {strconv.Itoa(uid)}}, 1)
			if err != nil {
				return err
			}
			if len(gs) == 0 {
				return fmt.Errorf("оценок по курсу %d нет (вы записаны?)", id)
			}
			g := gs[0]
			return app.emit(g, func(w io.Writer) {
				fmt.Fprintf(w, "Курс %d: баллы %.1f\n", g.Course, float64(g.Score))
				if g.UsersCount > 0 {
					fmt.Fprintf(w, "Место в рейтинге: %d из %d\n", g.RankPosition, g.UsersCount)
				}
				fmt.Fprintf(w, "Записались: %s | последний просмотр: %s\n", fmtTime(g.DateJoined), fmtTime(string(g.LastViewed)))
				if g.CertURL != "" {
					fmt.Fprintf(w, "Сертификат: %s (%s)\n", g.CertURL, fmtTime(g.CertIssued))
				} else {
					fmt.Fprintln(w, "Сертификат: не выдан")
				}
			})
		},
	}
}

// ---------- certificates ----------

func newCertificatesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "certificates",
		Short: "Мои сертификаты",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			uid, err := app.UserID(ctx)
			if err != nil {
				return err
			}
			cs, err := api.List[api.Certificate](ctx, app.Client(), "certificates", url.Values{"user": {strconv.Itoa(uid)}}, 0)
			if err != nil {
				return err
			}
			return app.emit(cs, func(w io.Writer) {
				if len(cs) == 0 {
					fmt.Fprintln(w, "Сертификатов пока нет.")
				}
				for _, c := range cs {
					fmt.Fprintf(w, "%s  [%s]  %s\n  %s\n", fmtTime(c.IssueDate), c.Type, c.CourseTitle, c.URL)
				}
			})
		},
	}
}
