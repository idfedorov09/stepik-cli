package stepik

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"golang.org/x/sync/errgroup"
)

const (
	// batchSize is the number of ids requested at once via ids[]=…
	batchSize = 30
	// batchConcurrency limits parallel batch requests.
	batchConcurrency = 4
	// maxPages guards against endless pagination.
	maxPages = 200
)

// Object is implemented by every API resource type. ResourceName returns the
// collection name, which is both the URL segment and the response envelope key.
type Object interface {
	ResourceName() string
}

// ID is the type of a resource identifier: most resources use integers,
// progresses and last-steps use strings.
type ID interface {
	~int | ~string
}

func resourceName[T Object]() string {
	var zero T
	return zero.ResourceName()
}

type pageMeta struct {
	HasNext bool `json:"has_next"`
}

func decodeEnvelope[T Object](env map[string]json.RawMessage) ([]T, error) {
	key := resourceName[T]()
	raw, ok := env[key]
	if !ok {
		return nil, fmt.Errorf("response has no %q key", key)
	}
	var items []T
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("decoding %q: %w", key, err)
	}
	return items, nil
}

// Get fetches a single object by id.
func Get[T Object, I ID](ctx context.Context, c *Client, id I) (*T, error) {
	name := resourceName[T]()
	var env map[string]json.RawMessage
	if err := c.Get(ctx, fmt.Sprintf("/api/%s/%v", name, id), nil, &env); err != nil {
		return nil, err
	}
	items, err := decodeEnvelope[T](env)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s/%v не найден", name, id)
	}
	return &items[0], nil
}

// List fetches a collection page by page. A non-positive limit means no limit.
func List[T Object](ctx context.Context, c *Client, q url.Values, limit int) ([]T, error) {
	name := resourceName[T]()
	q = cloneValues(q)
	var all []T
	for page := 1; page <= maxPages; page++ {
		q.Set("page", strconv.Itoa(page))
		var env map[string]json.RawMessage
		if err := c.Get(ctx, "/api/"+name, q, &env); err != nil {
			return all, err
		}
		items, err := decodeEnvelope[T](env)
		if err != nil {
			return all, err
		}
		all = append(all, items...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		var meta pageMeta
		if raw, ok := env["meta"]; ok {
			if err := json.Unmarshal(raw, &meta); err != nil {
				return all, fmt.Errorf("decoding meta of %s: %w", name, err)
			}
		}
		if !meta.HasNext {
			break
		}
	}
	return all, nil
}

// GetMany fetches objects by ids in concurrent batches. Duplicate and zero
// ids are skipped. The order of the result is unspecified; index it by ID.
func GetMany[T Object, I ID](ctx context.Context, c *Client, ids []I) ([]T, error) {
	ids = uniqueNonZero(ids)
	if len(ids) == 0 {
		return nil, nil
	}
	name := resourceName[T]()
	var batches [][]I
	for start := 0; start < len(ids); start += batchSize {
		batches = append(batches, ids[start:min(start+batchSize, len(ids))])
	}
	results := make([][]T, len(batches))
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(batchConcurrency)
	for i, batch := range batches {
		g.Go(func() error {
			q := url.Values{"page_size": {strconv.Itoa(batchSize)}}
			for _, id := range batch {
				q.Add("ids[]", fmt.Sprint(id))
			}
			var env map[string]json.RawMessage
			if err := c.Get(ctx, "/api/"+name, q, &env); err != nil {
				return err
			}
			items, err := decodeEnvelope[T](env)
			results[i] = items
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var out []T
	for _, r := range results {
		out = append(out, r...)
	}
	return out, nil
}

func uniqueNonZero[I ID](ids []I) []I {
	var zero I
	seen := make(map[I]bool, len(ids))
	out := make([]I, 0, len(ids))
	for _, id := range ids {
		if id == zero || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func cloneValues(q url.Values) url.Values {
	out := url.Values{}
	for k, v := range q {
		out[k] = append([]string(nil), v...)
	}
	return out
}
