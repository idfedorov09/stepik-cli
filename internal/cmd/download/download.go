// Package download implements the 'stepik download' command.
package download

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	cmdutil "github.com/idfedorov09/stepik-cli/internal/cmd/util"
	"github.com/idfedorov09/stepik-cli/internal/iostreams"
	"github.com/idfedorov09/stepik-cli/internal/printers"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/util/templates"
)

// maxNameRunes limits the length of generated directory names.
const maxNameRunes = 50

var downloadLong = templates.LongDesc(`
	Сохраняет содержимое на диск (только чтение с Stepik):

	  <dir>/lesson.md                       весь урок одним Markdown-файлом
	  <dir>/step_<pos>_<id>.md              текст каждого шага
	  <dir>/step_<pos>_<id>.<lang>.vtt/.txt субтитры (если есть)
	  <dir>/step_<pos>_<id>.mp4             видео — только с флагом --videos

	Для курса создаётся структура NN_Раздел/NN_Урок/. Уже скачанные видео пропускаются
	(можно безопасно запускать повторно). Видео защищены авторскими правами — скачивайте
	для личного использования.`)

// Result summarizes a download.
type Result struct {
	Dir                   string `json:"dir"`
	Lessons               int    `json:"lessons"`
	Steps                 int    `json:"steps"`
	VideosDownloaded      int    `json:"videos_downloaded"`
	VideosSkippedExisting int    `json:"videos_skipped_existing"`
	Subtitles             int    `json:"subtitles"`
	VideoBytes            int64  `json:"video_bytes"`
}

// Options holds the parameters shared by the 'stepik download' subcommands.
type Options struct {
	Dir        string
	Videos     bool
	Quality    int
	Subtitles  bool
	TheoryOnly bool
	Workers    int

	PrintFlags *printers.PrintFlags
	printer    printers.ResourcePrinter
	client     *stepik.Client
	// httpClient fetches videos and subtitles. It has no overall timeout
	// because videos may be large.
	httpClient *http.Client

	iostreams.IOStreams
}

// NewOptions returns Options with defaults.
func NewOptions(streams iostreams.IOStreams) *Options {
	return &Options{
		Quality:    720,
		Subtitles:  true,
		Workers:    3,
		PrintFlags: printers.NewPrintFlags(),
		IOStreams:  streams,
	}
}

// NewCmdDownload returns the 'download' command with its subcommands.
func NewCmdDownload(f cmdutil.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewOptions(streams)
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Скачать урок или курс: текст шагов, субтитры и (с --videos) видео",
		Long:  downloadLong,
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(cmd.Help())
		},
	}
	fs := cmd.PersistentFlags()
	fs.StringVar(&o.Dir, "dir", o.Dir, "каталог назначения")
	fs.BoolVar(&o.Videos, "videos", o.Videos, "скачивать видео")
	fs.IntVar(&o.Quality, "quality", o.Quality, "желаемое качество видео (360/540/720/1080); берётся ближайшее не выше")
	fs.BoolVar(&o.Subtitles, "subtitles", o.Subtitles, "скачивать субтитры")
	fs.BoolVar(&o.TheoryOnly, "theory-only", o.TheoryOnly, "не сохранять .md для задач, только теорию и видео")
	fs.IntVar(&o.Workers, "workers", o.Workers, "параллельных загрузок видео")

	cmd.AddCommand(newCmdLesson(f, o), newCmdCourse(f, o))
	return cmd
}

// Complete fills in fields derived from the factory and flags.
func (o *Options) Complete(f cmdutil.Factory) error {
	var err error
	if o.client, err = f.Client(); err != nil {
		return err
	}
	if o.httpClient == nil {
		o.httpClient = &http.Client{}
	}
	o.printer, err = o.PrintFlags.ToPrinter(printers.HumanPrinter(printResult))
	return err
}

// Validate checks that the options are consistent.
func (o *Options) Validate(cmd *cobra.Command) error {
	if o.Workers < 1 {
		return cmdutil.UsageErrorf(cmd, "--workers должен быть не меньше 1")
	}
	if o.Quality <= 0 {
		return cmdutil.UsageErrorf(cmd, "--quality должен быть положительным")
	}
	return nil
}

// run executes a download into dir and prints the summary.
func (o *Options) run(ctx context.Context, dir string, fn func(ctx context.Context, d *downloader) error) error {
	d := &downloader{opts: o}
	if err := fn(ctx, d); err != nil {
		return err
	}
	return o.printer.PrintObj(d.stats.result(dir), o.Out)
}

func printResult(r Result, w io.Writer) error {
	_, err := fmt.Fprintf(w, "Готово: %s\nУроков: %d, шагов: %d, субтитров: %d, видео: %d (пропущено готовых: %d, %.1f МБ)\n",
		r.Dir, r.Lessons, r.Steps, r.Subtitles, r.VideosDownloaded, r.VideosSkippedExisting, float64(r.VideoBytes)/1e6)
	return err
}
