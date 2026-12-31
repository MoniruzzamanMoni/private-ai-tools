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
	Topic  string   // what the question is about, for the graphs
	Ask    string   // the made-up text or question, for people
	Rules  []string // what a right answer needs, one for each group
	Run    func(ctx context.Context, m *ai.Model) ([]Check, error)
}

// Report is one model's result.
type Report struct {
	Model    string            `json:"model"`
	Scores   map[string][2]int `json:"scores"` // right, total
	Median   float64           `json:"median_seconds"`
	Failures []string          `json:"failures"`

	Right   int      `json:"right"` // questions with every check right
	Total   int      `json:"total"`
	Answers []Answer `json:"answers"` // one for each question
}

// Answer is how a model did on one question. It is right when Why is empty.
type Answer struct {
	Why     []string `json:"why,omitempty"` // what is wrong with it
	Reply   string   `json:"reply,omitempty"`
	Seconds float64  `json:"seconds"`
}

// maxReply is how much of a reply is kept, in characters.
const maxReply = 2000

func short(s string) string {
	if r := []rune(s); len(r) > maxReply {
		return string(r[:maxReply]) + "…"
	}
	return s
}

// perQuestion is how long a model may take for one question.
const perQuestion = 5 * time.Minute

// Run scores one model. A server error stops it, because it says nothing about the model.
func Run(ctx context.Context, m *ai.Model, cases []Case, progress func(Answer)) (*Report, error) {
	r := &Report{Model: m.Name, Scores: map[string][2]int{}, Failures: []string{}, Answers: []Answer{}}
	var secs []float64
	for _, c := range cases {
		start := time.Now()
		m.Last = ""
		one, cancel := context.WithTimeout(ctx, perQuestion)
		checks, err := c.Run(one, m)
		late := one.Err() != nil && ctx.Err() == nil
		cancel()
		if err != nil {
			switch {
			case late:
				err = errors.New("it took longer than 5 minutes")
			case errors.Is(err, ai.ErrUnreadable):
				err = errors.New("the answer couldn't be used")
			default:
				return nil, err
			}
			checks = nil
			for _, g := range c.Groups {
				checks = append(checks, Check{g, err})
			}
		}
		took := time.Since(start).Seconds()
		secs = append(secs, took)
		var why []string
		for _, k := range checks {
			s := r.Scores[k.Group]
			s[1]++
			if k.Err == nil {
				s[0]++
			} else {
				r.Failures = append(r.Failures, fmt.Sprintf("%s · %s: %v", c.Name, k.Group, k.Err))
				if text := k.Err.Error(); len(why) == 0 || why[len(why)-1] != text {
					why = append(why, text)
				}
			}
			r.Scores[k.Group] = s
		}
		r.Total++
		if why == nil {
			r.Right++
		}
		a := Answer{why, short(m.Last), took}
		r.Answers = append(r.Answers, a)
		progress(a)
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
