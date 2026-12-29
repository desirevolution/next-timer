package server

import (
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestTimerIDsOpaqueAcrossServiceRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	seen := map[string]bool{}
	valid := regexp.MustCompile(`^[a-z2-7]{16}$`)
	for i := 0; i < 3; i++ {
		s, err := NewService(path, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 20; j++ {
			id := s.Start("test", time.Minute).ID
			if !valid.MatchString(id) || seen[id] {
				t.Fatalf("invalid or reused timer ID %q", id)
			}
			seen[id] = true
		}
		if len(s.Snapshot().Timers) != 20 {
			t.Fatal("timer overwritten")
		}
	}
}
