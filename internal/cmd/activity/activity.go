// Package activity implements the 'stepik activity' command.
package activity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

var (
	activityLong = templates.LongDesc(`
		Число решённых шагов по дням, текущий и рекордный стрик, суммы за 7, 30
		и 365 дней.`)

	activityExample = templates.Examples(`
		# Активность за последние две недели
		stepik activity

		# Активность за месяц в JSON
		stepik activity --days 30 -o json`)
)

// dailyNote explains the order of Activity.Daily to machine readers.
const dailyNote = "последний элемент — сегодня, порядок от старых к новым"

// Activity summarizes the user's solved steps per day.
type Activity struct {
	CurrentStreak int    `json:"current_streak"`
	LongestStreak int    `json:"longest_streak"`
	Last7Days     int    `json:"last_7_days"`
	Last30Days    int    `json:"last_30_days"`
	Last365Days   int    `json:"last_365_days"`
	Daily         []int  `json:"daily"`
	DailyNote     string `json:"daily_note"`
	// Today is the number of steps solved today; it is shown to humans only.
	Today int `json:"-"`
}

// Options holds the parameters of 'stepik activity'.
type Options struct {
	Days int

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	userID     func(ctx context.Context) (int, error)

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{Days: 14, PrintFlags: printers.NewPrintFlags(), IOStreams: streams}
}

// NewCmdActivity returns the 'activity' command.
func NewCmdActivity(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:     "activity",
		Short:   "Моя активность по дням (решённые шаги) и стрик",
		Long:    activityLong,
		Example: activityExample,
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(f))
			cmdutil.CheckErr(o.Run(cmd.Context()))
		},
	}
	cmd.Flags().IntVar(&o.Days, "days", o.Days, "сколько последних дней показать")
	o.PrintFlags.AddFlags(cmd)
	return cmd
}

// Complete fills in fields derived from the factory and flags.
func (o *Options) Complete(f cmdutil.Factory) error {
	var err error
	if o.client, err = f.AuthenticatedClient(); err != nil {
		return err
	}
	o.userID = f.CurrentUserID
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printActivity))
	return err
}

// Run prints the activity of the current user.
func (o *Options) Run(ctx context.Context) error {
	uid, err := o.userID(ctx)
	if err != nil {
		return err
	}
	q := url.Values{"user": {strconv.Itoa(uid)}}
	acts, err := stepik.List[stepik.UserActivity](ctx, o.client, q, 1)
	if err != nil {
		return err
	}
	if len(acts) == 0 {
		return errors.New("активность не найдена")
	}
	return o.printer.PrintObj(newActivity(acts[0], o.Days), o.Out)
}

// newActivity summarizes a, keeping the last days entries of the daily series
// (all of them if days is not positive).
func newActivity(a stepik.UserActivity, days int) Activity {
	pins := a.Pins
	if pins == nil {
		pins = []int{}
	}
	daily := pins
	if days > 0 && len(daily) > days {
		daily = daily[len(daily)-days:]
	}
	out := Activity{
		CurrentStreak: a.CurrentStreak,
		LongestStreak: a.LongestStreak,
		Last7Days:     sumLast(pins, 7),
		Last30Days:    sumLast(pins, 30),
		Last365Days:   sumLast(pins, 365),
		Daily:         daily,
		DailyNote:     dailyNote,
	}
	if len(pins) > 0 {
		out.Today = pins[len(pins)-1]
	}
	return out
}

// sumLast returns the sum of the last n elements of xs.
func sumLast(xs []int, n int) int {
	s := 0
	for _, x := range xs[max(0, len(xs)-n):] {
		s += x
	}
	return s
}

func printActivity(a Activity, w io.Writer) error {
	fmt.Fprintf(w, "Сегодня решено: %d\nТекущий стрик: %d дн. (рекорд %d)\n", a.Today, a.CurrentStreak, a.LongestStreak)
	fmt.Fprintf(w, "За 7 дней: %d | 30 дней: %d | год: %d\n", a.Last7Days, a.Last30Days, a.Last365Days)
	_, err := fmt.Fprintf(w, "Последние %d дн.: %v\n", len(a.Daily), a.Daily)
	return err
}
