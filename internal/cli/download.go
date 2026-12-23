package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"

	"github.com/idfedorov09/stepik-cli/internal/api"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/resolve"
)

type dlOpts struct {
	Dir      string
	Videos   bool
	Quality  int
	Subs     bool
	Workers  int
	TextOnly bool // не создавать .md для задач (только теория)
}

type dlStats struct {
	Lessons, Steps, Videos, Subtitles, Skipped atomic.Int32
	Bytes                                      atomic.Int64
}

func newDownloadCmd() *cobra.Command {
	var o dlOpts
	c := &cobra.Command{
		Use:   "download",
		Short: "Скачать урок или курс: текст шагов, субтитры и (с --videos) видео",
		Long: `Сохраняет содержимое на диск (только чтение с Stepik):

  <dir>/lesson.md                      весь урок одним Markdown-файлом
  <dir>/step_<pos>_<id>.md             текст каждого шага
  <dir>/step_<pos>_<id>.<lang>.vtt/.txt субтитры (если есть)
  <dir>/step_<pos>_<id>.mp4            видео — только с флагом --videos

Для курса создаётся структура NN_Раздел/NN_Урок/. Уже скачанные видео пропускаются
(можно безопасно запускать повторно). Видео защищены авторскими правами — скачивайте для личного использования.`,
	}
	c.PersistentFlags().StringVar(&o.Dir, "dir", "", "каталог назначения")
	c.PersistentFlags().BoolVar(&o.Videos, "videos", false, "скачивать видео")
	c.PersistentFlags().IntVar(&o.Quality, "quality", 720, "желаемое качество видео (360/540/720/1080); берётся ближайшее не выше")
	c.PersistentFlags().BoolVar(&o.Subs, "subtitles", true, "скачивать субтитры")
	c.PersistentFlags().BoolVar(&o.TextOnly, "theory-only", false, "не сохранять .md для задач, только теорию и видео")
	c.PersistentFlags().IntVar(&o.Workers, "workers", 3, "параллельных загрузок видео")

	c.AddCommand(&cobra.Command{
		Use:   "lesson <id|url>",
		Short: "Скачать один урок",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := resolve.Lesson(args[0])
			if err != nil {
				return err
			}
			l, err := api.One[api.Lesson](ctx, app.Client(), "lessons", id)
			if err != nil {
				return err
			}
			steps, err := lessonSteps(ctx, *l)
			if err != nil {
				return err
			}
			dir := o.Dir
			if dir == "" {
				dir = fmt.Sprintf("%d_%s", l.ID, slug(l.Title, 50))
			}
			st := &dlStats{}
			if err := downloadLesson(ctx, *l, steps, dir, o, st); err != nil {
				return err
			}
			return reportDownload(dir, st)
		},
	})

	c.AddCommand(&cobra.Command{
		Use:   "course <id|url>",
		Short: "Скачать весь курс",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := resolve.Course(args[0])
			if err != nil {
				return err
			}
			t, err := loadTree(ctx, id, true)
			if err != nil {
				return err
			}
			dir := o.Dir
			if dir == "" {
				dir = fmt.Sprintf("%d_%s", id, slug(t.Course.Title, 50))
			}
			st := &dlStats{}
			for si, s := range t.Sections {
				for li, l := range s.Lessons {
					var steps []api.Step
					for _, sn := range l.Steps {
						steps = append(steps, sn.Step)
					}
					p := filepath.Join(dir, fmt.Sprintf("%02d_%s", si+1, slug(s.Sec.Title, 50)), fmt.Sprintf("%02d_%s", li+1, slug(l.Lesson.Title, 50)))
					if err := downloadLesson(ctx, l.Lesson, steps, p, o, st); err != nil {
						return err
					}
				}
			}
			return reportDownload(dir, st)
		},
	})
	return c
}

func reportDownload(dir string, st *dlStats) error {
	res := map[string]any{"dir": dir, "lessons": st.Lessons.Load(), "steps": st.Steps.Load(), "videos_downloaded": st.Videos.Load(),
		"videos_skipped_existing": st.Skipped.Load(), "subtitles": st.Subtitles.Load(), "video_bytes": st.Bytes.Load()}
	return app.emit(res, func(w io.Writer) {
		fmt.Fprintf(w, "Готово: %s\nУроков: %d, шагов: %d, субтитров: %d, видео: %d (пропущено готовых: %d, %.1f МБ)\n",
			dir, st.Lessons.Load(), st.Steps.Load(), st.Subtitles.Load(), st.Videos.Load(), st.Skipped.Load(), float64(st.Bytes.Load())/1e6)
	})
}

func lessonSteps(ctx context.Context, l api.Lesson) ([]api.Step, error) {
	ss, err := api.ByIDs[api.Step](ctx, app.Client(), "steps", api.IntIDs(l.Steps))
	if err != nil {
		return nil, err
	}
	by := map[int]api.Step{}
	for _, s := range ss {
		by[s.ID] = s
	}
	var out []api.Step
	for _, id := range l.Steps {
		if s, ok := by[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// pickVideo выбирает ссылку: точное качество, иначе ближайшее не выше, иначе самое низкое.
func pickVideo(v *api.Video, want int) (url string, quality int) {
	if v == nil || len(v.Urls) == 0 {
		return "", 0
	}
	type q struct {
		n   int
		url string
	}
	var qs []q
	for _, u := range v.Urls {
		n, _ := strconv.Atoi(strings.TrimSuffix(u.Quality, "p"))
		qs = append(qs, q{n, u.URL})
	}
	sort.Slice(qs, func(i, j int) bool { return qs[i].n > qs[j].n })
	for _, c := range qs {
		if c.n <= want {
			return c.url, c.n
		}
	}
	last := qs[len(qs)-1]
	return last.url, last.n
}

func downloadLesson(ctx context.Context, l api.Lesson, steps []api.Step, dir string, o dlOpts, st *dlStats) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "→ урок %d: %s\n", l.ID, l.Title)
	st.Lessons.Add(1)

	var all strings.Builder
	fmt.Fprintf(&all, "# %s\n\nhttps://stepik.org/lesson/%d\n", l.Title, l.ID)

	type vjob struct{ url, path string }
	var vjobs []vjob
	for _, s := range steps {
		base := filepath.Join(dir, fmt.Sprintf("step_%02d_%d", s.Position, s.ID))
		text := htmlmd.Convert(s.Block.Text)
		fmt.Fprintf(&all, "\n---\n\n## Шаг %d (%s)\n\n%s\n", s.Position, s.Block.Name, text)
		if !(o.TextOnly && s.IsQuiz()) {
			md := fmt.Sprintf("# Шаг %d.%d (%s)\n\n%s\n\n%s\n", l.ID, s.Position, s.Block.Name, stepURL(l.ID, s.Position), text)
			if err := os.WriteFile(base+".md", []byte(md), 0o644); err != nil {
				return err
			}
		}
		st.Steps.Add(1)

		if o.Subs {
			for _, sf := range s.Block.Subtitles {
				raw, err := fetchPlain(ctx, sf.URL)
				if err != nil {
					fmt.Fprintf(os.Stderr, "  ! субтитры %s шага %d: %v\n", sf.Language, s.ID, err)
					continue
				}
				_ = os.WriteFile(fmt.Sprintf("%s.%s.vtt", base, sf.Language), raw, 0o644)
				_ = os.WriteFile(fmt.Sprintf("%s.%s.txt", base, sf.Language), []byte(subtitleText(string(raw))), 0o644)
				st.Subtitles.Add(1)
			}
		}
		if o.Videos && s.Block.Video != nil {
			if u, _ := pickVideo(s.Block.Video, o.Quality); u != "" {
				vjobs = append(vjobs, vjob{u, base + ".mp4"})
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "lesson.md"), []byte(all.String()), 0o644); err != nil {
		return err
	}
	return api.ForEach(ctx, o.Workers, len(vjobs), func(ctx context.Context, i int) error {
		n, skipped, err := downloadFile(ctx, vjobs[i].url, vjobs[i].path)
		if err != nil {
			return fmt.Errorf("видео %s: %w", filepath.Base(vjobs[i].path), err)
		}
		if skipped {
			st.Skipped.Add(1)
		} else {
			st.Videos.Add(1)
			st.Bytes.Add(n)
			fmt.Fprintf(os.Stderr, "  ✓ %s (%.1f МБ)\n", filepath.Base(vjobs[i].path), float64(n)/1e6)
		}
		return nil
	})
}

func fetchPlain(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// downloadFile скачивает url в path через временный .part; готовый файл с тем же размером пропускает.
func downloadFile(ctx context.Context, url, path string) (n int64, skipped bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := (&http.Client{}).Do(req) // без общего таймаута: видео бывают большими
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if fi, err := os.Stat(path); err == nil && resp.ContentLength > 0 && fi.Size() == resp.ContentLength {
		return 0, true, nil
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, false, err
	}
	n, err = io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return 0, false, err
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		os.Remove(tmp)
		return 0, false, fmt.Errorf("обрыв загрузки: %d из %d байт", n, resp.ContentLength)
	}
	return n, false, os.Rename(tmp, path)
}
