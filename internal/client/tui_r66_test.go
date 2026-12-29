package client

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/desirevolution/next-timer/internal/protocol"
)

func press(m tuiModel, code rune, mod tea.KeyMod) (tuiModel, tea.Cmd) {
	next, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
	return next.(tuiModel), cmd
}

func TestR66PinAcrossViewsAndSnapshots(t *testing.T) {
	m := sampleTUI()
	m, _ = press(m, tea.KeyRight, 0)
	if m.watchID != "5" || m.mode != overviewMode {
		t.Fatal("right must pin")
	}
	m, _ = updated(m, "f")
	s := m.snap
	s.Timers = append(append([]protocol.TimerView(nil), s.Timers...), protocol.TimerView{ID: "6", Name: "New", Status: "running", DeadlineMS: m.now.Add(time.Minute).UnixMilli()})
	m = m.handleSnapshot(s)
	if m.target().ID != "5" {
		t.Fatal("external start changed pin")
	}
	m, _ = updated(m, "f")
	if m.target().ID != "5" {
		t.Fatal("layout changed pin")
	}
	m, _ = updated(m, "a")
	if m.watchID != "" || m.target().ID != "6" {
		t.Fatal("auto failed")
	}
	for _, mode := range []tuiMode{overviewMode, watchMode} {
		m.mode = mode
		for _, k := range []string{"w", "x"} {
			n, cmd := updated(m, k)
			if cmd != nil || n.mode != mode {
				t.Fatal("legacy key active", k)
			}
		}
		m2, cmd := updated(m, "s")
		if cmd != nil || m2.mode != confirmStopMode || m2.confirmID != "6" {
			t.Fatal("stop key failed")
		}
	}
}
func TestR66AdjustmentBoundToLocalID(t *testing.T) {
	m := sampleTUI()
	m.locals = &localStore{}
	m.localOnly = true
	m.remote = protocol.Snapshot{}
	a := m.locals.create(2*time.Minute, "A")
	b := m.locals.create(3*time.Minute, "B")
	m = m.refreshLocal().newWatch(a.ID)
	m, _ = updated(m, "e")
	m.input = "+30s"
	m.watchID = b.ID
	if !strings.Contains(renderTUI(m), "→") {
		t.Fatal("no preview")
	}
	m, cmd := updated(m, "enter")
	if cmd == nil {
		t.Fatal("no adjustment")
	}
	if result := cmd().(actionMsg); result.err != nil {
		t.Fatal(result.err)
	}
	s := m.locals.snapshot()
	if s[0].DurationMS != 150000 || s[1].DurationMS != 180000 {
		t.Fatal("wrong adjusted timer", s)
	}
	m = m.refreshLocal().newWatch(a.ID)
	m, _ = updated(m, "e")
	m.input = "-200h"
	if _, cmd = updated(m, "enter"); cmd != nil {
		t.Fatal("invalid delta dispatched")
	}
	m.input = "-3m"
	if _, _, _, err := m.adjustmentPreview(); err != nil {
		t.Fatal(err)
	}
	m.locals.control(a.ID, "stop", "")
	m = m.refreshLocal()
	if _, cmd = updated(m, "enter"); cmd != nil {
		t.Fatal("missing target retargeted")
	}
}
func TestR66NewDialogHistoryAndPinnedOverview(t *testing.T) {
	m := sampleTUI()
	m.localOnly = true
	m.locals = &localStore{}
	m.remote = protocol.Snapshot{}
	m = m.refreshLocal()
	m, _ = updated(m, "n")
	m, cmd := updated(m, "enter")
	if cmd != nil || m.mode != newMode {
		t.Fatal("invalid start closed dialog")
	}
	m.input = "2m Kaffee"
	m, cmd = press(m, tea.KeyEnter, tea.ModAlt)
	if cmd == nil {
		t.Fatal("missing start")
	}
	x := cmd().(actionMsg)
	n, _ := m.Update(x)
	m = n.(tuiModel)
	if m.mode != overviewMode || m.watchID != x.started.ID {
		t.Fatal("Alt+Enter must pin")
	}
	m, _ = updated(m, "n")
	m.input = "draft"
	m, _ = press(m, tea.KeyUp, 0)
	if m.input != "2m0s Kaffee" {
		t.Fatal("history", m.input)
	}
	m, _ = press(m, tea.KeyDown, 0)
	if m.input != "draft" {
		t.Fatal("draft lost")
	}
}
func TestR66FinishDoesNotInterruptDialog(t *testing.T) {
	m := sampleTUI()
	m, _ = updated(m, "n")
	m.input = "5m Draft"
	s := m.snap
	s.Timers = append([]protocol.TimerView(nil), s.Timers...)
	s.Timers[0].Status = "finished"
	s.Timers[1].Status = "finished"
	m = m.handleSnapshot(s)
	if m.mode != newMode || m.input != "5m Draft" || m.doneID != "2" || !strings.Contains(m.message, "Workshop") {
		t.Fatal("lost completion or draft")
	}
	m.now = m.now.Add(2999 * time.Millisecond)
	m = m.advanceAfterDone()
	if m.doneID == "" {
		t.Fatal("short completion")
	}
	m.now = m.now.Add(time.Millisecond)
	m = m.advanceAfterDone()
	if m.doneID != "" || m.mode != newMode || m.input != "5m Draft" {
		t.Fatal("dialog interrupted")
	}
}
func TestR66AttachedOwnershipThroughHelpAndDashboard(t *testing.T) {
	m := sampleTUI().newWatch("5")
	m.cliLaunch = true
	m, _ = updated(m, "f")
	m, _ = press(m, tea.KeyLeft, 0)
	m, _ = updated(m, "a")
	m, _ = updated(m, "n")
	if m.target().ID != "5" || m.mode != overviewMode {
		t.Fatal("attached target changed")
	}
	m, _ = updated(m, "?")
	s := m.snap
	s.Timers = append([]protocol.TimerView(nil), s.Timers...)
	s.Timers[1].Status = "finished"
	m = m.handleSnapshot(s)
	if !m.attachedTimerFinished() {
		t.Fatal("attached help prevented exit")
	}
}
