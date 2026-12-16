package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Note struct {
	ID      string    `json:"id"`
	Body    string    `json:"body"` // HTML from the contenteditable editor
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

type Todo struct {
	ID      string     `json:"id"`
	Text    string     `json:"text"`
	Done    bool       `json:"done"`
	Created time.Time  `json:"created"`
	DoneAt  *time.Time `json:"doneAt,omitempty"`
}

type data struct {
	Notes []Note `json:"notes"`
	Todos []Todo `json:"todos"`
}

// Store keeps everything in one JSON file; pasted images live as files next to it.
// shortcut: whole file is rewritten on every save, fine up to a few MB of notes; move to SQLite if it grows.
type Store struct {
	mu  sync.Mutex
	dir string
	d   data
	now func() time.Time
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "img"), 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, now: time.Now}
	b, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.d); err != nil {
		return nil, err // refuse to start rather than overwrite a corrupt file
	}
	return s, nil
}

// save writes atomically so a crash mid-write never loses existing notes.
func (s *Store) save() error {
	b, err := json.Marshal(s.d)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "data.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "data.json"))
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- notes ----

func (s *Store) ListNotes() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Note{}, s.d.Notes...)
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

func (s *Store) NewNote() (Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.now()
	n := Note{ID: newID(), Created: t, Updated: t}
	s.d.Notes = append(s.d.Notes, n)
	return n, s.save()
}

func (s *Store) SaveNote(id, body string) (Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Notes {
		if s.d.Notes[i].ID == id {
			s.d.Notes[i].Body = body
			s.d.Notes[i].Updated = s.now()
			return s.d.Notes[i], s.save()
		}
	}
	return Note{}, errors.New("note not found")
}

func (s *Store) DeleteNote(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, n := range s.d.Notes {
		if n.ID == id {
			s.d.Notes = append(s.d.Notes[:i], s.d.Notes[i+1:]...)
			return s.save()
		}
	}
	return nil
}

// ---- todos ----

func (s *Store) ListTodos() []Todo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Todo{}, s.d.Todos...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Done != out[j].Done {
			return !out[i].Done
		}
		return out[i].Created.After(out[j].Created)
	})
	return out
}

func (s *Store) AddTodo(text string) (Todo, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Todo{}, errors.New("empty todo")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := Todo{ID: newID(), Text: text, Created: s.now()}
	s.d.Todos = append(s.d.Todos, t)
	return t, s.save()
}

func (s *Store) ToggleTodo(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Todos {
		t := &s.d.Todos[i]
		if t.ID == id {
			t.Done = !t.Done
			t.DoneAt = nil
			if t.Done {
				now := s.now()
				t.DoneAt = &now
			}
			return s.save()
		}
	}
	return errors.New("todo not found")
}

func (s *Store) DeleteTodo(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.d.Todos {
		if t.ID == id {
			s.d.Todos = append(s.d.Todos[:i], s.d.Todos[i+1:]...)
			return s.save()
		}
	}
	return nil
}

// ---- images ----

var imgExt = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}

// SaveImage stores a pasted image and returns the URL the frontend should use.
func (s *Store) SaveImage(mime, b64 string) (string, error) {
	ext, ok := imgExt[mime]
	if !ok {
		return "", errors.New("unsupported image type " + mime)
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", err
	}
	name := newID() + ext
	if err := os.WriteFile(filepath.Join(s.dir, "img", name), b, 0o644); err != nil {
		return "", err
	}
	return "/img/" + name, nil
}

// ImagePath maps /img/<name> to a file, never outside the img dir.
func (s *Store) ImagePath(urlPath string) string {
	return filepath.Join(s.dir, "img", filepath.Base(urlPath))
}

// ---- stats ----

type Stats struct {
	Days          map[string]int `json:"days"` // "2006-01-02" (local) -> activity count
	Notes         int            `json:"notes"`
	TodosOpen     int            `json:"todosOpen"`
	TodosDone     int            `json:"todosDone"`
	DoneRate      int            `json:"doneRate"` // percent
	CurrentStreak int            `json:"currentStreak"`
	LongestStreak int            `json:"longestStreak"`
	ActiveDays    int            `json:"activeDays"`
}

const dayFmt = "2006-01-02"

// Stats counts activity per local day: notes created + notes edited (once per day) + todos completed.
// shortcut: edits only count on the note's last-updated day, since edit history isn't kept.
func (s *Store) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Stats{Days: map[string]int{}, Notes: len(s.d.Notes)}
	for _, n := range s.d.Notes {
		c := n.Created.Local().Format(dayFmt)
		st.Days[c]++
		if u := n.Updated.Local().Format(dayFmt); u != c {
			st.Days[u]++
		}
	}
	for _, t := range s.d.Todos {
		if t.Done {
			st.TodosDone++
			if t.DoneAt != nil {
				st.Days[t.DoneAt.Local().Format(dayFmt)]++
			}
		} else {
			st.TodosOpen++
		}
	}
	if total := st.TodosDone + st.TodosOpen; total > 0 {
		st.DoneRate = st.TodosDone * 100 / total
	}
	st.ActiveDays = len(st.Days)
	st.CurrentStreak, st.LongestStreak = streaks(st.Days, s.now())
	return st
}

// streaks: current counts back from today (or yesterday, so an unfinished today doesn't reset it).
func streaks(days map[string]int, now time.Time) (current, longest int) {
	keys := make([]string, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	run := 0
	var prev time.Time
	for _, k := range keys {
		d, _ := time.ParseInLocation(dayFmt, k, time.Local)
		if run > 0 && prev.AddDate(0, 0, 1).Format(dayFmt) == k {
			run++
		} else {
			run = 1
		}
		prev = d
		longest = max(longest, run)
	}
	day := now.Local()
	if days[day.Format(dayFmt)] == 0 {
		day = day.AddDate(0, 0, -1)
	}
	for days[day.Format(dayFmt)] > 0 {
		current++
		day = day.AddDate(0, 0, -1)
	}
	return current, longest
}
