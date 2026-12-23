package stepik

import (
	"context"
	"net/url"
	"strconv"
)

// SubmissionFilter selects the submissions of a user.
type SubmissionFilter struct {
	User int
	// Step restricts results to one step; zero means any step.
	Step int
	// Status is "correct", "wrong" or "" for any.
	Status string
	// Limit caps the number of results; non-positive means no limit.
	Limit int
}

// ListSubmissions returns submissions matching f, newest first.
func ListSubmissions(ctx context.Context, c *Client, f SubmissionFilter) ([]Submission, error) {
	q := url.Values{"user": {strconv.Itoa(f.User)}, "order": {"desc"}}
	if f.Step != 0 {
		q.Set("step", strconv.Itoa(f.Step))
	}
	if f.Status != "" {
		q.Set("status", f.Status)
	}
	return List[Submission](ctx, c, q, f.Limit)
}

// AttemptsOf fetches the attempts of submissions indexed by attempt id.
func AttemptsOf(ctx context.Context, c *Client, subs []Submission) (map[int]*Attempt, error) {
	ids := make([]int, 0, len(subs))
	for _, s := range subs {
		ids = append(ids, s.Attempt)
	}
	attempts, err := GetMany[Attempt](ctx, c, ids)
	if err != nil {
		return nil, err
	}
	m := make(map[int]*Attempt, len(attempts))
	for i := range attempts {
		m[attempts[i].ID] = &attempts[i]
	}
	return m, nil
}
