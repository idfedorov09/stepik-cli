// Package api — тонкий read-only клиент Stepik REST API.
//
// Намеренно содержит только GET-запросы: CLI предназначен для наблюдения.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const BaseURL = "https://stepik.org"

// Authorizer выдаёт Bearer-токен.
type Authorizer interface {
	Token(ctx context.Context, force bool) (string, error)
}

type Client struct {
	HTTP *http.Client
	Base string
	Auth Authorizer // nil — анонимный доступ
	UA   string
}

func New(auth Authorizer) *Client {
	return &Client{
		HTTP: &http.Client{Timeout: 60 * time.Second},
		Base: BaseURL,
		Auth: auth,
		UA:   "stepik-cli/0.1 (+https://github.com/idfedorov09/stepik-cli)",
	}
}

// Error — ошибка HTTP-уровня.
type Error struct {
	Status int
	Path   string
	Body   string
}

func (e *Error) Error() string {
	b := e.Body
	if len(b) > 300 {
		b = b[:300] + "…"
	}
	return fmt.Sprintf("stepik API %s: HTTP %d: %s", e.Path, e.Status, strings.TrimSpace(b))
}

// Get выполняет GET и декодирует JSON-ответ в out.
func (c *Client) Get(ctx context.Context, path string, q url.Values, out any) error {
	u := c.Base + path
	if len(q) > 0 {
		u += "?" + encodeQuery(q)
	}
	body, err := c.do(ctx, u, path)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(body, out)
}

// encodeQuery не экранирует квадратные скобки в ids[] — так читаемее и API это принимает.
func encodeQuery(q url.Values) string {
	return strings.NewReplacer("%5B", "[", "%5D", "]").Replace(q.Encode())
}

func (c *Client) do(ctx context.Context, u, path string) ([]byte, error) {
	forced := false
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.UA)
		req.Header.Set("Accept", "application/json")
		if c.Auth != nil {
			tok, err := c.Auth.Token(ctx, forced)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			if sleep(ctx, backoff(attempt)) != nil {
				return nil, ctx.Err()
			}
			continue
		}
		b, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		switch {
		case resp.StatusCode == 401 && c.Auth != nil && !forced:
			forced = true
			continue
		case resp.StatusCode == 429 || resp.StatusCode >= 500:
			lastErr = &Error{resp.StatusCode, path, string(b)}
			d := backoff(attempt)
			if ra, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
				d = time.Duration(ra) * time.Second
			}
			if sleep(ctx, d) != nil {
				return nil, ctx.Err()
			}
			continue
		case resp.StatusCode >= 400:
			return nil, &Error{resp.StatusCode, path, string(b)}
		}
		return b, nil
	}
	return nil, lastErr
}

func backoff(attempt int) time.Duration { return time.Duration(1<<attempt) * 500 * time.Millisecond }

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type meta struct {
	HasNext bool `json:"has_next"`
}

// decodeList достаёт массив по ключу resource из конверта ответа.
func decodeList[T any](body map[string]json.RawMessage, key string) ([]T, error) {
	raw, ok := body[key]
	if !ok {
		return nil, fmt.Errorf("в ответе нет ключа %q", key)
	}
	var items []T
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("разбор %q: %w", key, err)
	}
	return items, nil
}

// List загружает коллекцию постранично. limit<=0 — без ограничения.
func List[T any](ctx context.Context, c *Client, resource string, q url.Values, limit int) ([]T, error) {
	var all []T
	if q == nil {
		q = url.Values{}
	}
	for page := 1; page <= 200; page++ {
		q.Set("page", strconv.Itoa(page))
		var env map[string]json.RawMessage
		if err := c.Get(ctx, "/api/"+resource, q, &env); err != nil {
			return all, err
		}
		items, err := decodeList[T](env, resource)
		if err != nil {
			return all, err
		}
		all = append(all, items...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		var m meta
		_ = json.Unmarshal(env["meta"], &m)
		if !m.HasNext {
			break
		}
	}
	return all, nil
}

// One загружает один объект по id.
func One[T any](ctx context.Context, c *Client, resource string, id any) (*T, error) {
	var env map[string]json.RawMessage
	if err := c.Get(ctx, fmt.Sprintf("/api/%s/%v", resource, id), nil, &env); err != nil {
		return nil, err
	}
	items, err := decodeList[T](env, resource)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s/%v не найден", resource, id)
	}
	return &items[0], nil
}

const batchSize = 30

// ByIDs грузит объекты пачками по ids[]=…, параллельно (до 4 запросов).
// Порядок результата не гарантируется — сопоставляйте по ID.
func ByIDs[T any](ctx context.Context, c *Client, resource string, ids []string) ([]T, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var chunks [][]string
	for i := 0; i < len(ids); i += batchSize {
		j := min(i+batchSize, len(ids))
		chunks = append(chunks, ids[i:j])
	}
	res := make([][]T, len(chunks))
	err := ForEach(ctx, 4, len(chunks), func(ctx context.Context, i int) error {
		q := url.Values{}
		for _, id := range chunks[i] {
			q.Add("ids[]", id)
		}
		q.Set("page_size", strconv.Itoa(batchSize))
		var env map[string]json.RawMessage
		if err := c.Get(ctx, "/api/"+resource, q, &env); err != nil {
			return err
		}
		items, err := decodeList[T](env, resource)
		res[i] = items
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []T
	for _, r := range res {
		out = append(out, r...)
	}
	return out, nil
}

// IntIDs преобразует []int в []string.
func IntIDs(ids []int) []string {
	s := make([]string, len(ids))
	for i, v := range ids {
		s[i] = strconv.Itoa(v)
	}
	return s
}

// ForEach запускает fn для 0..n-1 с ограничением параллелизма; возвращает первую ошибку.
func ForEach(ctx context.Context, workers, n int, fn func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
		sem   = make(chan struct{}, workers)
	)
	for i := 0; i < n; i++ {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(ctx, i); err != nil {
				once.Do(func() { first = err; cancel() })
			}
		}(i)
	}
	wg.Wait()
	return first
}
