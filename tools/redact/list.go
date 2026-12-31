package redact

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
)

// Entry is a private value that must always be hidden.
type Entry struct {
	Text string `json:"text"`
	Type string `json:"type"`
}

// List is a person's own private list. On disk it is encrypted with their
// password. It is only readable here between Unlock and Lock.
type List struct {
	mu      sync.Mutex
	path    string
	key     []byte // nil while it is locked
	salt    []byte
	entries []Entry
}

type listFile struct {
	Rounds int    `json:"rounds"`
	Salt   []byte `json:"salt"`
	Box    []byte `json:"box"` // the nonce and the encrypted entries
}

const (
	rounds     = 600_000 // for PBKDF2 with SHA-256, as OWASP advises
	minWord    = 8
	maxEntries = 500
	maxEntry   = 200
)

// keyFrom is PBKDF2 with SHA-256, for a key of 32 bytes.
func keyFrom(password string, salt []byte, rounds int) []byte {
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write(salt)
	mac.Write(binary.BigEndian.AppendUint32(nil, 1))
	u := mac.Sum(nil)
	key := append([]byte(nil), u...)
	for i := 1; i < rounds; i++ {
		mac.Reset()
		mac.Write(u)
		u = mac.Sum(u[:0])
		for k := range key {
			key[k] ^= u[k]
		}
	}
	return key
}

func seal(key []byte) cipher.AEAD {
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // the key always has 32 bytes
	}
	a, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return a
}

// State is "none", "locked" or "open".
func (l *List) State() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state()
}

func (l *List) state() string {
	if l.key != nil {
		return "open"
	}
	if _, err := os.Stat(l.path); errors.Is(err, os.ErrNotExist) {
		return "none"
	}
	return "locked" // also when it can't be read: better to ask than to skip it
}

var errLocked = errors.New("your private list is locked")

// Create starts an empty list.
func (l *List) Create(password string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.state() != "none" {
		return errors.New("there is a private list already")
	}
	if utf8.RuneCountInString(password) < minWord {
		return fmt.Errorf("use a password of at least %d characters", minWord)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	l.salt, l.key, l.entries = salt, keyFrom(password, salt, rounds), nil
	if err := l.save(); err != nil {
		l.key = nil
		return err
	}
	return nil
}

// Unlock opens the list until Lock, or until the app stops.
func (l *List) Unlock(password string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, err := os.ReadFile(l.path)
	if err != nil {
		return err
	}
	var f listFile
	if json.Unmarshal(b, &f) != nil || f.Rounds < 1000 || f.Rounds > 10_000_000 || len(f.Box) < 12 {
		return fmt.Errorf("%s is damaged", l.path)
	}
	key := keyFrom(password, f.Salt, f.Rounds)
	text, err := seal(key).Open(nil, f.Box[:12], f.Box[12:], nil)
	if err != nil {
		return errors.New("that password doesn't open the list")
	}
	var entries []Entry
	if err := json.Unmarshal(text, &entries); err != nil {
		return fmt.Errorf("%s is damaged", l.path)
	}
	l.key, l.salt, l.entries = key, f.Salt, entries
	return nil
}

// Lock forgets the entries and the key.
func (l *List) Lock() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.key, l.entries = nil, nil
}

// Delete removes the list for good. It needs no password: a forgotten one must
// not leave the person stuck.
func (l *List) Delete() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l.key, l.entries = nil, nil
	return nil
}

func (l *List) save() error {
	text, err := json.Marshal(l.entries)
	if err != nil {
		return err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	return app.WriteFile(l.path, listFile{rounds, l.salt, seal(l.key).Seal(nonce, nonce, text, nil)})
}

// Entries returns the open list, newest first.
func (l *List) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []Entry{}
	for i := len(l.entries) - 1; i >= 0; i-- {
		out = append(out, l.entries[i])
	}
	return out
}

// change edits a copy, and keeps it only when it is saved.
func (l *List) change(f func([]Entry) ([]Entry, error)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.key == nil {
		return errLocked
	}
	old := l.entries
	next, err := f(append([]Entry(nil), old...))
	if err != nil {
		return err
	}
	l.entries = next
	if err := l.save(); err != nil {
		l.entries = old
		return err
	}
	return nil
}

func at(list []Entry, text string) int {
	all := newValue(text, "").all
	for i, e := range list {
		if newValue(e.Text, "").all == all {
			return i
		}
	}
	return -1
}

// Add puts one value on the list. Without a type it guesses one.
func (l *List) Add(text, typ string) error {
	text = strings.Join(strings.Fields(text), " ")
	n := 0
	for _, w := range words(text) {
		n += utf8.RuneCountInString(w.plain)
	}
	if typ == "" {
		typ = guess(text)
	}
	switch {
	case n < 3 && !strings.ContainsFunc(text, noSpaces) || n < 2:
		return fmt.Errorf("“%s” is too short: it would hide ordinary words too", text)
	case utf8.RuneCountInString(text) > maxEntry:
		return fmt.Errorf("one value can have up to %d characters", maxEntry)
	case typ == "secret":
		return errors.New("passwords and keys don't belong on this list")
	case labels[typ] == "":
		return errors.New("there is no such type")
	}
	return l.change(func(list []Entry) ([]Entry, error) {
		if i := at(list, text); i >= 0 {
			list[i] = Entry{text, typ}
			return list, nil
		}
		if len(list) >= maxEntries {
			return nil, fmt.Errorf("the list can hold %d values", maxEntries)
		}
		return append(list, Entry{text, typ}), nil
	})
}

// Remove takes a value off the list.
func (l *List) Remove(text string) error {
	return l.change(func(list []Entry) ([]Entry, error) {
		if i := at(list, text); i >= 0 {
			return append(list[:i], list[i+1:]...), nil
		}
		return list, nil
	})
}

var (
	reCompany = regexp.MustCompile(`(?i)\b(?:ltd|limited|b\.?v\.?|n\.?v\.?|inc|gmbh|llc|llp|plc|s\.?a\.?|ag|corp|corporation|company|bank|group|foundation|university)(?:\W|$)`)
	reHasNum  = regexp.MustCompile(`\d`)
)

func guess(text string) string {
	d := digits(newValue(text, "").all)
	letters := strings.IndexFunc(text, unicode.IsLetter) >= 0
	switch {
	case reEmail.MatchString(text):
		return "email"
	case !letters && len(d) >= 9 && len(d) <= 15 && strings.ContainsAny(text[:1], "+(0"):
		return "phone"
	case d == "" && reCompany.MatchString(text):
		return "company"
	case d == "":
		return "person"
	case letters && strings.Contains(text, " ") && !ibanOK(strings.ToUpper(text)) && len(strings.Fields(text)) > 1 && len(d) < 9:
		return "address"
	}
	return "id"
}

// finding is a place in a text where a value of the list stands.
type finding struct {
	span
	entry Entry
	value string // the entry, or the part of an address that was found
}

// Find returns where the values of the list are in a text. names are the first
// and last names of people on the list, which are less certain: "Grace" or
// "Will" can be ordinary words. It finds nothing while the list is locked.
func (l *List) Find(text string) (sure []finding, names []Item) {
	l.mu.Lock()
	entries := append([]Entry(nil), l.entries...)
	l.mu.Unlock()
	if len(entries) == 0 {
		return nil, nil
	}
	list := words(text)
	var taken []span
	for _, e := range entries {
		look := []string{e.Text}
		if e.Type == "address" { // also the street or the postcode alone
			for _, p := range strings.Split(e.Text, ",") {
				if reHasNum.MatchString(p) && strings.IndexFunc(p, unicode.IsLetter) >= 0 && utf8.RuneCountInString(newValue(p, "").all) >= 5 {
					look = append(look, strings.TrimSpace(p))
				}
			}
		}
		for i, t := range look {
			if i > 0 && t == e.Text {
				continue
			}
			for _, s := range newValue(t, e.Type).in(text, list) {
				if i > 0 && s.hits(taken) {
					continue
				}
				taken = append(taken, s)
				sure = append(sure, finding{s, e, t})
			}
		}
	}
	owner := map[string][]string{}
	for _, e := range entries {
		w := words(e.Text)
		if e.Type != "person" || len(w) < 2 {
			continue
		}
		for _, n := range []string{w[0].plain, w[len(w)-1].plain} {
			if utf8.RuneCountInString(n) >= 3 && digits(n) == "" {
				owner[n] = append(owner[n], e.Text)
			}
		}
	}
	seen := map[string]bool{}
	for _, w := range list {
		who, t := owner[w.plain], text[w.from:w.to]
		first, _ := utf8.DecodeRuneInString(t)
		if len(who) == 0 || seen[t] || unicode.IsLower(first) || w.hits(taken) {
			continue
		}
		seen[t] = true
		it := Item{Text: t, Type: "person", By: "list"}
		if len(who) == 1 {
			it.Same = who[0]
		}
		names = append(names, it)
	}
	return sure, names
}

// Left lists the values that can still be read in a cleaned text. It looks at
// the result with fresh eyes, so a mistake in Hide can't go unnoticed.
func (l *List) Left(pieces []Piece) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, p := range pieces {
		if p.Item != "" && !p.Swap { // a placeholder
			continue
		}
		sure, _ := l.Find(p.Text)
		for _, f := range sure {
			if !seen[f.entry.Text] {
				seen[f.entry.Text] = true
				out = append(out, f.entry.Text)
			}
		}
	}
	return out
}

// choice is a detail with what the person decided: hide it or not.
type choice struct {
	Item
	On bool `json:"on"`
}

// merge adds the list to what was found. sure must be hidden, whatever the
// person chose. The names of people on the list join the choices.
func (l *List) merge(text string, found []choice) (sure []Item, all []choice) {
	places, names := l.Find(text)
	for _, f := range places {
		sure = append(sure, Item{Text: text[f.from:f.to], Type: f.entry.Type, By: "list", Same: f.value, at: []span{f.span}})
	}
	all = append([]choice{}, found...)
	for _, n := range names {
		known := false
		for i := range all {
			if all[i].Text == n.Text {
				known, all[i].Same = true, n.Same
			}
		}
		if !known {
			all = append(all, choice{n, true})
		}
	}
	return sure, all
}
