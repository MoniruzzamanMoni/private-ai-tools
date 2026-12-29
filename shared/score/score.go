// Package score runs a tool's test questions through the tool's own steps, so
// the numbers describe the tool and not only the model.
package score

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
)

// Check is one thing an answer got right (Err is nil) or wrong.
type Check struct {
	Group string
	Err   error
}

// Case is one test question. Groups lists its checks, so that an unusable
// answer can fail them all.
type Case struct {
	Name   string
	Groups []string
	Run    func(ctx context.Context, m *ai.Model) ([]Check, error)
}

// Report is one model's result.
type Report struct {
	Model    string            `json:"model"`
	Scores   map[string][2]int `json:"scores"` // right, total
	Median   float64           `json:"median_seconds"`
	Failures []string          `json:"failures"`
}

// Run scores one model. A server error stops it, because it says nothing about the model.
func Run(ctx context.Context, m *ai.Model, cases []Case, progress func(int)) (*Report, error) {
	r := &Report{Model: m.Name, Scores: map[string][2]int{}, Failures: []string{}}
	var secs []float64
	for i, c := range cases {
		start := time.Now()
		checks, err := c.Run(ctx, m)
		if err != nil {
			if !errors.Is(err, ai.ErrUnreadable) {
				return nil, err
			}
			checks = nil
			for _, g := range c.Groups {
				checks = append(checks, Check{g, err})
			}
		}
		secs = append(secs, time.Since(start).Seconds())
		for _, k := range checks {
			s := r.Scores[k.Group]
			s[1]++
			if k.Err == nil {
				s[0]++
			} else {
				r.Failures = append(r.Failures, fmt.Sprintf("%s · %s: %v", c.Name, k.Group, k.Err))
			}
			r.Scores[k.Group] = s
		}
		progress(i + 1)
	}
	if sort.Float64s(secs); len(secs) > 0 {
		r.Median = secs[len(secs)/2]
	}
	return r, nil
}

// Print writes a table of all reports, and every miss when verbose.
func Print(w io.Writer, groups []string, reports []*Report, verbose bool) {
	fmt.Fprintf(w, "\n%-24s", "Model")
	for _, g := range groups {
		fmt.Fprintf(w, "%-14s", g)
	}
	fmt.Fprintln(w, "Per question")
	for _, r := range reports {
		fmt.Fprintf(w, "%-24s", r.Model)
		for _, g := range groups {
			cell := "-"
			if s := r.Scores[g]; s[1] > 0 {
				cell = fmt.Sprintf("%d/%d", s[0], s[1])
			}
			fmt.Fprintf(w, "%-14s", cell)
		}
		fmt.Fprintf(w, "%.1f s\n", r.Median)
	}
	for _, r := range reports {
		if !verbose || len(r.Failures) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s missed:\n", r.Model)
		for _, f := range r.Failures {
			fmt.Fprintln(w, "  "+f)
		}
	}
}
