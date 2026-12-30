package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/radar"
)

// benchText is what the Test models button copies.
type benchText struct {
	name, text, version string
	tasks               int
}

func (s *Server) rankFile() string { return filepath.Join(filepath.Dir(s.file), "rankings.json") }

func (s *Server) benchOf(w http.ResponseWriter, tool string) (benchText, bool) {
	b, ok := s.benches[tool]
	if !ok {
		Fail(w, http.StatusNotFound, errors.New("this tool has no test"))
	}
	return b, ok
}

func (s *Server) benchText(w http.ResponseWriter, r *http.Request) {
	if b, ok := s.benchOf(w, r.URL.Query().Get("tool")); ok {
		Reply(w, map[string]any{"text": b.text, "tasks": b.tasks})
	}
}

// ranking asks Radar for new results and answers with everything known.
func (s *Server) ranking(w http.ResponseWriter, r *http.Request) {
	tool := r.URL.Query().Get("tool")
	b, ok := s.benchOf(w, tool)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	state := "on"
	got, err := s.radar.Ranking(ctx, tool)
	switch {
	case errors.Is(err, radar.ErrOld):
		state = "old"
	case err != nil:
		state = "off"
	}
	s.learn(tool, got, b.version)
	s.replyRanking(w, tool, b, map[string]any{"radar": state, "url": s.radar.URL + "/#tools/paste"})
}

func (s *Server) replyRanking(w http.ResponseWriter, tool string, b benchText, out map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	known := s.rank[tool]
	if known == nil {
		known = &radar.Result{}
	}
	out["models"] = radar.Rank(known.Models)
	out["old"] = len(known.Models) > 0 && known.Version != b.version
	Reply(w, out)
}

// learn adds results to the copy kept here.
func (s *Server) learn(tool string, add *radar.Result, current string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := radar.Merge(s.rank[tool], add, current)
	if next == nil || reflect.DeepEqual(next, s.rank[tool]) {
		return
	}
	s.rank[tool] = next
	_ = WriteFile(s.rankFile(), s.rank) // only a copy
}

// importRanking takes a results file that was saved in Radar.
func (s *Server) importRanking(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tool string          `json:"tool"`
		File json.RawMessage `json:"file"`
	}
	if !Read(w, r, &in) {
		return
	}
	b, ok := s.benchOf(w, in.Tool)
	if !ok {
		return
	}
	got, err := radar.ReadFile(in.File, in.Tool, b.name)
	if err != nil {
		Fail(w, http.StatusBadRequest, err)
		return
	}
	if got.Version != b.version {
		Fail(w, http.StatusConflict, errors.New("these results are from other questions than "+b.name+" uses now. Test the models again"))
		return
	}
	s.learn(in.Tool, got, b.version)
	s.replyRanking(w, in.Tool, b, map[string]any{"imported": len(got.Models)})
}
