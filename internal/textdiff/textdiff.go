// Package textdiff computes compact line-based diffs for displaying changes
// between two versions of a solution.
package textdiff

import (
	"fmt"
	"strings"
)

// contextLines is the number of unchanged lines kept around each change when
// a long unchanged run is collapsed.
const contextLines = 3

type op byte

const (
	opEqual  op = ' '
	opDelete op = '-'
	opInsert op = '+'
)

type line struct {
	op   op
	text string
}

// Lines returns a diff of a and b, one line per output line prefixed with
// "- " (removed), "+ " (added) or "  " (unchanged). Long unchanged runs are
// collapsed. Identical inputs yield "".
//
// The diff is computed from the longest common subsequence, which is O(n·m)
// in time and memory; it is intended for source files of modest size.
func Lines(a, b string) string {
	ls := diff(strings.Split(a, "\n"), strings.Split(b, "\n"))
	changed := false
	for _, l := range ls {
		if l.op != opEqual {
			changed = true
			break
		}
	}
	if !changed {
		return ""
	}
	return render(ls)
}

func diff(x, y []string) []line {
	n, m := len(x), len(y)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []line
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case x[i] == y[j]:
			out = append(out, line{opEqual, x[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, line{opDelete, x[i]})
			i++
		default:
			out = append(out, line{opInsert, y[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, line{opDelete, x[i]})
	}
	for ; j < m; j++ {
		out = append(out, line{opInsert, y[j]})
	}
	return out
}

func render(ls []line) string {
	var out []string
	emit := func(l line) { out = append(out, string(l.op)+" "+l.text) }
	for k := 0; k < len(ls); {
		if ls[k].op != opEqual {
			emit(ls[k])
			k++
			continue
		}
		end := k
		for end < len(ls) && ls[end].op == opEqual {
			end++
		}
		if end-k > 2*contextLines {
			for _, l := range ls[k : k+contextLines] {
				emit(l)
			}
			out = append(out, fmt.Sprintf("  … (%d одинаковых строк)", end-k-2*contextLines))
			for _, l := range ls[end-contextLines : end] {
				emit(l)
			}
		} else {
			for _, l := range ls[k:end] {
				emit(l)
			}
		}
		k = end
	}
	return strings.Join(out, "\n")
}
