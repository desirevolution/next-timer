package client

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/desirevolution/next-timer/internal/protocol"
)

func TestR67OverdueOrderAndSeparateCompletionEvents(t *testing.T) {
	m := sampleTUI()
	// Timer 5 was created earlier, but timer 2 expired first. Clamped
	// countdowns are both zero; expiry order must not become creation order.
	m.snap.Timers[0].CreatedAtMS = m.now.Add(-time.Minute).UnixMilli()
	m.snap.Timers[1].CreatedAtMS = m.now.Add(-2 * time.Minute).UnixMilli()
	m.snap.Timers[0].DeadlineMS = m.now.Add(-2 * time.Second).UnixMilli()
	m.snap.Timers[1].DeadlineMS = m.now.Add(-time.Second).UnixMilli()
	m.snap.Timers = append(m.snap.Timers, protocol.TimerView{ID: "6", Name: "Third", Status: "running", DeadlineMS: m.now.Add(time.Second).UnixMilli()})
	if tm := m.dashboardTimer(); tm == nil || tm.ID != "2" {
		t.Fatal("overdue timer changed focus")
	}
	m, _ = updated(m, "n")
	m.input = "5m Draft"
	s := m.snap
	for _, id := range []string{"2", "5", "6"} {
		s.Timers = append([]protocol.TimerView(nil), s.Timers...)
		findTimer(s, id).Status = "finished"
		m = m.handleSnapshot(s)
	}
	if m.doneID != "2" || m.mode != newMode || m.input != "5m Draft" || !strings.Contains(m.message, "Workshop, Third") {
		t.Fatalf("completion events lost: %s %s", m.doneID, m.message)
	}
	before := m.message
	m = m.handleSnapshot(s)
	if m.message != before {
		t.Fatal("duplicate completion notification")
	}
}

func TestR67StopAckCannotResurrectTimer(t *testing.T) {
	m := sampleTUI().newWatch("2")
	stale := m.snap
	m.remote = stale
	m.stoppingID = "2"
	next, _ := m.Update(actionMsg{stopped: true, targetID: "2"})
	m = next.(tuiModel)
	if findTimer(m.snap, "2") != nil || m.watchID != "" || len(m.stoppedIDs) != 1 {
		t.Fatal("stop not reconciled")
	}
	m = m.handleSnapshot(stale)
	if findTimer(m.snap, "2") != nil || len(m.stoppedIDs) != 1 {
		t.Fatal("stale snapshot restored a stopped timer")
	}
	fresh := stale
	fresh.Timers = withoutTimer(fresh.Timers, "2")
	m = m.handleSnapshot(fresh)
	if len(m.stoppedIDs) != 0 || m.dashboardTimer().ID != "5" {
		t.Fatal("stop marker not cleared")
	}
}

func TestR67LocalFinishedRetention(t *testing.T) {
	s := &localStore{}
	finished := s.create(time.Second, "Finished")
	running := s.create(time.Hour, "Running")
	paused := s.create(time.Hour, "Paused")
	if err := s.control(paused.ID, "pause", ""); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(finished.DeadlineMS).Add(time.Second)
	snap := s.snapshotAt(now)
	if snap[0].Status != "finished" || len(snap) != 3 {
		t.Fatal("completion not observable")
	}
	snap = s.snapshotAt(now.Add(localFinishedTTL - time.Second))
	if len(snap) != 3 {
		t.Fatal("finished removed too early")
	}
	snap = s.snapshotAt(now.Add(localFinishedTTL))
	if len(snap) != 2 || snap[0].ID != running.ID || snap[1].ID != paused.ID {
		t.Fatal("cleanup removed active timers or retained expired timer")
	}
	if last := s.completed(); last == nil || last.Name != "Finished" {
		t.Fatal("repeat history lost")
	}
}

func TestR67InputPasteAndSmallTerminal(t *testing.T) {
	m := sampleTUI()
	m.locals = &localStore{}
	m, _ = updated(m, "n")
	next, cmd := m.Update(tea.PasteMsg{Content: "!5m Tea\nTime"})
	m = next.(tuiModel)
	if cmd != nil || m.input != "!5m Tea Time" {
		t.Fatal("paste executed or lost", m.input)
	}
	plan, err := m.planStart(m.input)
	if err != nil || !plan.local || plan.Name != "Tea Time" {
		t.Fatal("preview not consistent", plan, err)
	}
	m.width, m.height = 32, 6
	view := ansi.Strip(renderTUI(m))
	assertFrame(t, view, 32, 6)
	if !strings.Contains(view, "Tea Time") || !strings.Contains(view, "05:00") {
		t.Fatal("small dialog lost input or preview", view)
	}
	m, _ = updated(m, "esc")
	m, _ = updated(m, "e")
	m.input = "+30s"
	view = ansi.Strip(renderTUI(m))
	if !strings.Contains(view, "+30s") || !strings.Contains(view, "→") {
		t.Fatal("small adjustment lost preview", view)
	}
	m, _ = updated(m, "esc")
	next, cmd = m.Update(tea.PasteMsg{Content: "s"})
	if cmd != nil || next.(tuiModel).mode != overviewMode {
		t.Fatal("paste outside editor acted as shortcut")
	}
	m.width, m.height = 30, 5
	m.section = favoritesSection
	view = ansi.Strip(renderTUI(m))
	if !strings.Contains(view, m.selectedFavorite().Name) || !strings.Contains(view, "05:00") {
		t.Fatal("small dashboard lost clock or active selection", view)
	}
}

func TestR67ClockCacheBoundedAndResize(t *testing.T) {
	a := largeClockAdaptive("12:34", 160, 45)
	for _, size := range [][2]int{{160, 45}, {80, 24}, {120, 30}, {160, 45}} {
		for _, clock := range []string{"12:34", "56:78", "90:12", "168:00:00"} {
			_ = largeClockAdaptive(clock, size[0], size[1])
		}
		clockGlyphs.Lock()
		n := len(clockGlyphs.glyphs)
		clockGlyphs.Unlock()
		if n > 11 {
			t.Fatal("glyph cache grew beyond one layout")
		}
	}
	if b := largeClockAdaptive("12:34", 160, 45); a != b {
		t.Fatal("resize/cache altered raster")
	}
}

func TestR67LocalControlWithoutStoreFailsClosed(t *testing.T) {
	msg := controlCmd("L1", "stop", "", nil)().(actionMsg)
	if msg.err == nil || msg.targetID != "L1" || !msg.stopped {
		t.Fatal("missing local store should fail without a network request")
	}
}

func TestR67HistoryDoesNotParseTimerNameAsDuration(t *testing.T) {
	m := sampleTUI()
	m.locals = &localStore{}
	m.localOnly = true
	m.localHistory = []protocol.RecentTimer{{Name: "2m Break", Duration: "1m", BrowserOnly: true, StartedAtMS: m.now.UnixMilli()}}
	m, _ = updated(m, "n")
	m, _ = press(m, tea.KeyUp, 0)
	plan, err := m.planStart(m.input)
	if err != nil || plan.Duration != time.Minute || plan.Name != "2m Break" {
		t.Fatalf("recall silently changed timer: %+v %v", plan, err)
	}
	_, cmd := updated(m, "enter")
	if cmd == nil {
		t.Fatal("recall did not start")
	}
	msg := cmd().(actionMsg)
	if msg.err != nil || msg.started.DurationMS != 60000 || msg.started.Name != "2m Break" {
		t.Fatal("start differs from preview")
	}
}
