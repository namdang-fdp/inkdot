package main

import (
	"testing"
	"time"
)

func TestStatsAndPersistence(t *testing.T) {
	time.Local = time.FixedZone("ICT", 7*3600)
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.Local) }

	// 06:30 local on the 14th is still the 13th in UTC: must land on the 14th.
	s.now = func() time.Time { return day(14, 6).Add(30 * time.Minute) }
	n, _ := s.NewNote()
	s.now = func() time.Time { return day(15, 22) }
	s.SaveNote(n.ID, "<p>hi</p>")
	td, _ := s.AddTodo("a")
	s.ToggleTodo(td.ID)
	s.AddTodo("b")
	s.now = func() time.Time { return day(10, 9) }
	old, _ := s.AddTodo("old")
	s.ToggleTodo(old.ID)

	s.now = func() time.Time { return day(16, 8) } // nothing today yet: streak still counts
	st := s.Stats()
	if st.Days["2026-12-14"] != 1 || st.Days["2026-12-15"] != 2 || st.Days["2026-12-10"] != 1 {
		t.Fatalf("days = %v", st.Days)
	}
	if st.CurrentStreak != 2 || st.LongestStreak != 2 || st.DoneRate != 66 || st.ActiveDays != 3 {
		t.Fatalf("stats = %+v", st)
	}

	// unchecking clears the completion day
	s.ToggleTodo(old.ID)
	if s.Stats().Days["2026-12-10"] != 0 {
		t.Fatal("uncheck should remove activity")
	}

	// reload from disk
	s2, err := OpenStore(dir)
	if err != nil || len(s2.ListNotes()) != 1 || len(s2.ListTodos()) != 3 {
		t.Fatalf("reload: %v %d %d", err, len(s2.ListNotes()), len(s2.ListTodos()))
	}

	if p := s.ImagePath("/img/../../data.json"); p != dir+"/img/data.json" {
		t.Fatalf("path escape: %s", p)
	}
}
