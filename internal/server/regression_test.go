package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRepeatBeforeNextTick(t *testing.T) {
	s, err := NewService(filepath.Join(t.TempDir(), "data"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	a := s.Start("A", time.Second)
	b := s.Start("B", time.Second)
	now := time.Now()
	s.timers[a.ID].Deadline = now.Add(-2 * time.Second)
	s.timers[b.ID].Deadline = now.Add(-time.Second)
	r, err := s.RepeatLast()
	if err != nil || r.Name != "B" {
		t.Fatalf("repeat %v %v", r, err)
	}
	for _, id := range []string{a.ID, b.ID} {
		if s.timers[id].Status != "finished" {
			t.Fatal(id)
		}
	}
}

func TestAdjustKeepsRepeatableDuration(t *testing.T) {
	s, err := NewService(filepath.Join(t.TempDir(), "data"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	a := s.Start("A", 168*time.Hour)
	s.timers[a.ID].Deadline = time.Now().Add(167 * time.Hour)
	if _, err = s.Control(a.ID, "adjust", time.Minute); err == nil {
		t.Fatal("accepted overlong duration")
	}
	if _, err = s.Control(a.ID, "stop", 0); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RepeatLast(); err != nil {
		t.Fatal(err)
	}
}

func TestClearRecentFailureKeepsHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	s, err := NewService(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	s.Start("A", time.Second)
	if err = os.Remove(path + ".recent.json"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path+".recent.json", 0700); err != nil {
		t.Fatal(err)
	}
	if s.ClearRecent() == nil || len(s.recent) != 1 {
		t.Fatal("lost history on failed clear")
	}
}
