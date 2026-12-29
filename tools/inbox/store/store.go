// Package store keeps emails and results in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox/mail"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox/triage"
)

// Item is an email with what the model made of it.
type Item struct {
	*mail.Email
	Result *triage.Result `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
}

type file struct {
	Items map[string]*Item `json:"items"`
}

// Store is safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	path string
	data file
}

// Open loads the store in dir. The folder is made when there is something to save.
func Open(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "inbox.json")}
	b, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(b, &s.data); err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", s.path, err)
		}
	}
	if s.data.Items == nil {
		s.data.Items = map[string]*Item{}
	}
	return s, nil
}

func (s *Store) save() error { return app.WriteFile(s.path, s.data) }

// Add saves new emails and returns how many weren't there yet.
func (s *Store) Add(list []*mail.Email) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, e := range list {
		if _, ok := s.data.Items[e.ID]; !ok {
			s.data.Items[e.ID] = &Item{Email: e}
			n++
		}
	}
	if n == 0 {
		return 0, nil
	}
	return n, s.save()
}

// Items returns copies, newest first.
func (s *Store) Items() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Item, 0, len(s.data.Items))
	for _, it := range s.data.Items {
		out = append(out, *it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date.Equal(out[j].Date) {
			return out[i].ID < out[j].ID
		}
		return out[i].Date.After(out[j].Date)
	})
	return out
}

// SetResult stores a result, or an error message, for one email.
func (s *Store) SetResult(id string, r *triage.Result, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.data.Items[id]
	if !ok {
		return nil
	}
	it.Result, it.Error = r, msg
	return s.save()
}

func (s *Store) backupPath() string { return filepath.Join(filepath.Dir(s.path), "backup.json") }

// HasBackup reports whether saved results exist.
func (s *Store) HasBackup() bool {
	_, err := os.Stat(s.backupPath())
	return err == nil
}

// Backup saves the current results for a later Reset.
func (s *Store) Backup() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := map[string]*triage.Result{}
	for id, it := range s.data.Items {
		if it.Result != nil {
			res[id] = it.Result
		}
	}
	if len(res) == 0 {
		return errors.New("there are no results to save yet")
	}
	return app.WriteFile(s.backupPath(), res)
}

// Reset clears every result. With a backup, all but the newest live emails
// get their saved result back.
func (s *Store) Reset(live int) error {
	res := map[string]*triage.Result{}
	if live >= 0 {
		b, err := os.ReadFile(s.backupPath())
		if err != nil {
			return errors.New("there is no saved run to restore")
		}
		if err := json.Unmarshal(b, &res); err != nil {
			return fmt.Errorf("the saved run is damaged: %w", err)
		}
	}
	order := s.Items()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, it := range order {
		cur := s.data.Items[it.ID]
		cur.Result, cur.Error = nil, ""
		if live >= 0 && i >= live {
			cur.Result = res[it.ID]
		}
	}
	return s.save()
}

// Clear deletes every email, result and saved run.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Items = map[string]*Item{}
	if err := os.Remove(s.backupPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
