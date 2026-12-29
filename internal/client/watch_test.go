package client

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

func TestWatchArgs(t *testing.T) {
	sel, compact, err := watchArgs([]string{"--compact", "hello"})
	if err != nil || !compact || sel != "hello" {
		t.Fatalf("watch args: %s %t %v", sel, compact, err)
	}
	if _, _, err = watchArgs([]string{"a", "b"}); err == nil {
		t.Fatal("multiple selector accepted")
	}
}
func TestRenderWatch(t *testing.T) {
	now := time.Now()
	timer := protocol.TimerView{ID: "x", Name: "Kaffee", Status: "running", DeadlineMS: now.Add(2 * time.Minute).UnixMilli(), DurationMS: (5 * time.Minute).Milliseconds()}
	snap := protocol.Snapshot{Timers: []protocol.TimerView{timer}}
	compact := compactFrame(snap, "", false, connLive, now, 80)
	if !strings.Contains(compact, "02:00") || !strings.Contains(compact, "Kaffee") || !strings.Contains(compact, "Läuft") {
		t.Fatalf("unexpected compact %q", compact)
	}
}

func TestCompactSelectionAndCells(t *testing.T) {
	now := time.Now()
	a := protocol.TimerView{ID: "a", Name: "Kaffee 日本語 ☕\n\x1b[31m", Status: "running", DeadlineMS: now.Add(time.Minute).UnixMilli()}
	b := protocol.TimerView{ID: "b", Name: "Paused", Status: "paused", RemainingMS: 120000}
	s := protocol.Snapshot{Timers: []protocol.TimerView{b, a}, FocusID: "b"}
	if got := watchTarget(s, "", false); got == nil || got.ID != "a" {
		t.Fatal(got)
	}
	if got := watchTarget(s, "b", true); got == nil || got.ID != "b" {
		t.Fatal(got)
	}
	for _, width := range []int{20, 30, 40, 80, 0} {
		frame := compactFrame(s, "a", true, connOffline, now.Add(time.Hour), width)
		if width > 0 && ansi.StringWidth(frame) > width {
			t.Fatalf("width %d: %q", width, frame)
		}
		if strings.ContainsAny(frame, "\n\r\x1b") {
			t.Fatalf("control in frame %q", frame)
		}
		if width == 0 && !strings.Contains(frame, "Bestätigung ausstehend") {
			t.Fatal(frame)
		}
	}
	s.Timers = s.Timers[:1]
	if watchTarget(s, "", false) != nil {
		t.Fatal("paused timer auto-selected")
	}
	if frame := compactFrame(s, "a", true, connLive, now, 0); !strings.Contains(frame, "Abschluss unbekannt") {
		t.Fatal(frame)
	}
}
