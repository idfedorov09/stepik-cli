package download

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

	"golang.org/x/sync/errgroup"

	"github.com/idfedorov09/stepik-cli/internal/filename"
	"github.com/idfedorov09/stepik-cli/internal/htmlmd"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
	"github.com/idfedorov09/stepik-cli/internal/subtitles"
)

const subtitleTimeout = 60 * time.Second

type stats struct {
	lessons   atomic.Int32
	steps     atomic.Int32
	videos    atomic.Int32
	skipped   atomic.Int32
	subtitles atomic.Int32
	bytes     atomic.Int64
}

func (s *stats) result(dir string) Result {
	return Result{
		Dir:                   dir,
		Lessons:               int(s.lessons.Load()),
		Steps:                 int(s.steps.Load()),
		VideosDownloaded:      int(s.videos.Load()),
		VideosSkippedExisting: int(s.skipped.Load()),
		Subtitles:             int(s.subtitles.Load()),
		VideoBytes:            s.bytes.Load(),
	}
}

type downloader struct {
	opts  *Options
	stats stats
}

type videoJob struct {
	url  string
	path string
}

func lessonDir(root string, sectionIdx int, sectionTitle string, lessonIdx int, lessonTitle string) string {
	return filepath.Join(
		root,
		fmt.Sprintf("%02d_%s", sectionIdx+1, filename.Sanitize(sectionTitle, maxNameRunes)),
		fmt.Sprintf("%02d_%s", lessonIdx+1, filename.Sanitize(lessonTitle, maxNameRunes)),
	)
}

func (d *downloader) lesson(ctx context.Context, l stepik.Lesson, steps []stepik.Step, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fmt.Fprintf(d.opts.ErrOut, "→ урок %d: %s\n", l.ID, l.Title)
	d.stats.lessons.Add(1)

	var combined strings.Builder
	fmt.Fprintf(&combined, "# %s\n\n%s\n", l.Title, stepik.LessonURL(l.ID))

	var jobs []videoJob
	for _, s := range steps {
		base := filepath.Join(dir, fmt.Sprintf("step_%02d_%d", s.Position, s.ID))
		text := htmlmd.Convert(s.Block.Text)
		fmt.Fprintf(&combined, "\n---\n\n## Шаг %d (%s)\n\n%s\n", s.Position, s.Block.Name, text)

		if !(d.opts.TheoryOnly && s.IsQuiz()) {
			md := fmt.Sprintf("# Шаг %d.%d (%s)\n\n%s\n\n%s\n", l.ID, s.Position, s.Block.Name, stepik.StepURL(l.ID, s.Position), text)
			if err := os.WriteFile(base+".md", []byte(md), 0o644); err != nil {
				return err
			}
		}
		d.stats.steps.Add(1)

		if d.opts.Subtitles {
			d.saveSubtitles(ctx, base, s)
		}
		if d.opts.Videos && s.Block.Video != nil {
			if u, _ := pickVideo(s.Block.Video, d.opts.Quality); u != "" {
				jobs = append(jobs, videoJob{url: u, path: base + ".mp4"})
			}
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "lesson.md"), []byte(combined.String()), 0o644); err != nil {
		return err
	}
	return d.downloadVideos(ctx, jobs)
}

func (d *downloader) saveSubtitles(ctx context.Context, base string, s stepik.Step) {
	for _, sf := range s.Block.Subtitles {
		raw, err := d.fetchBytes(ctx, sf.URL)
		if err != nil {
			fmt.Fprintf(d.opts.ErrOut, "  ! субтитры %s шага %d: %v\n", sf.Language, s.ID, err)
			continue
		}
		if err := os.WriteFile(fmt.Sprintf("%s.%s.vtt", base, sf.Language), raw, 0o644); err != nil {
			fmt.Fprintf(d.opts.ErrOut, "  ! запись субтитров %s шага %d: %v\n", sf.Language, s.ID, err)
			continue
		}
		txt := subtitles.PlainText(string(raw))
		_ = os.WriteFile(fmt.Sprintf("%s.%s.txt", base, sf.Language), []byte(txt), 0o644)
		d.stats.subtitles.Add(1)
	}
}

func (d *downloader) fetchBytes(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, subtitleTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.opts.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (d *downloader) downloadVideos(ctx context.Context, jobs []videoJob) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(d.opts.Workers)
	for _, job := range jobs {
		g.Go(func() error {
			n, skipped, err := d.downloadFile(ctx, job.url, job.path)
			if err != nil {
				return fmt.Errorf("видео %s: %w", filepath.Base(job.path), err)
			}
			if skipped {
				d.stats.skipped.Add(1)
				return nil
			}
			d.stats.videos.Add(1)
			d.stats.bytes.Add(n)
			fmt.Fprintf(d.opts.ErrOut, "  ✓ %s (%.1f МБ)\n", filepath.Base(job.path), float64(n)/1e6)
			return nil
		})
	}
	return g.Wait()
}

// downloadFile downloads url into path via a temporary .part file; an existing
// file whose size matches Content-Length is skipped.
func (d *downloader) downloadFile(ctx context.Context, url, path string) (written int64, skipped bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := d.opts.httpClient.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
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
	n, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return 0, false, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return 0, false, closeErr
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		_ = os.Remove(tmp)
		return 0, false, fmt.Errorf("обрыв загрузки: %d из %d байт", n, resp.ContentLength)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return 0, false, err
	}
	return n, false, nil
}

// pickVideo chooses the highest-quality video rendition not exceeding want,
// falling back to the lowest available rendition.
func pickVideo(v *stepik.Video, want int) (url string, quality int) {
	if v == nil || len(v.URLs) == 0 {
		return "", 0
	}
	type rendition struct {
		q   int
		url string
	}
	rs := make([]rendition, 0, len(v.URLs))
	for _, u := range v.URLs {
		q, _ := strconv.Atoi(strings.TrimSuffix(u.Quality, "p"))
		rs = append(rs, rendition{q: q, url: u.URL})
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].q > rs[j].q })
	for _, r := range rs {
		if r.q <= want {
			return r.url, r.q
		}
	}
	last := rs[len(rs)-1]
	return last.url, last.q
}
