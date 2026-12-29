package client

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/desirevolution/next-timer/internal/protocol"
)

func richTUI() tuiModel {
	m := sampleTUI()
	m.snap.Groups = []string{"Küche", "Arbeit"}
	m.snap.Templates = nil
	for i := 0; i < 8; i++ {
		group := "Küche"
		if i >= 4 {
			group = "Arbeit"
		}
		if i == 7 {
			group = ""
		}
		shortcut := ""
		if i == 0 {
			shortcut = "0"
		}
		if i == 5 {
			shortcut = "2"
		}
		m.snap.Templates = append(m.snap.Templates, protocol.Template{ID: fmt.Sprint(i), Group: group, Name: fmt.Sprintf("Fav-%d 日本語 ☕ extra langer Name", i), Duration: "25m", Shortcut: shortcut, BrowserOnly: i == 6})
	}
	m.snap.Timers = append(m.snap.Timers, protocol.TimerView{ID: "L1", Name: "Wäsche 日本語", Status: "paused", Local: true, RemainingMS: 125000, DurationMS: 240000})
	m.section = favoritesSection
	m.favoriteIndex = 7
	return m
}
func assertFrame(t *testing.T, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > h {
		t.Fatalf("%dx%d height %d", w, h, len(lines))
	}
	for _, line := range lines {
		if n := ansi.StringWidth(line); n > w {
			t.Fatalf("%dx%d width %d: %q", w, h, n, ansi.Strip(line))
		}
	}
}
func TestR65FrameMatrix(t *testing.T) {
	for _, lang := range []string{"de", "en"} {
		_ = SetLanguage(lang)
		for _, size := range [][2]int{{160, 45}, {120, 32}, {80, 24}, {72, 19}, {60, 16}, {40, 12}, {20, 8}, {8, 5}, {1, 1}} {
			for _, mode := range []tuiMode{overviewMode, watchMode, newMode, adjustMode, confirmStopMode, helpMode} {
				for _, light := range []bool{false, true} {
					m := richTUI()
					m.width = size[0]
					m.height = size[1]
					m.mode = mode
					m.watchID = "2"
					m.lightBackground = light
					m.input = "!1m " + strings.Repeat("日本語☕", 40)
					m.adjustID, m.adjustName = "2", m.input
					m.confirmName = m.input
					m.confirmID = "a123456789012345"
					m.message = "Fehler: " + strings.Repeat("日本語", 30)
					assertFrame(t, renderTUI(m), m.width, m.height)
				}
			}
			m := richTUI()
			m.snap.Timers = nil
			m.width = size[0]
			m.height = size[1]
			assertFrame(t, renderTUI(m), m.width, m.height)
		}
	}
	_ = SetLanguage("de")
}
func TestR65FavoriteOrderAndSelection(t *testing.T) {
	m := richTUI()
	m.snap.Templates[0], m.snap.Templates[7] = m.snap.Templates[7], m.snap.Templates[0]
	list := m.favorites()
	if list[len(list)-1].Group != "" || list[0].Group != "Küche" {
		t.Fatalf("bad group order: %+v", list)
	}
	m.favoriteIndex = 4
	id := m.selectedFavorite().ID
	s := m.snap
	s.Groups = []string{"Arbeit", "Küche"}
	m = m.handleSnapshot(s)
	if m.selectedFavorite().ID != id {
		t.Fatal("selection changed during reorder")
	}
	for _, size := range [][2]int{{160, 45}, {80, 24}, {40, 12}} {
		m.width = size[0]
		m.height = size[1]
		name := strings.Fields(m.selectedFavorite().Name)[0]
		if view := ansi.Strip(renderTUI(m)); !strings.Contains(view, name) {
			t.Fatalf("selected favorite missing at %v: %s", size, view)
		}
	}
	m, cmd := updated(m, "enter")
	if cmd == nil {
		t.Fatal("favorite cannot be started")
	}
}
func TestR65PausedFallbackAndTimerOrder(t *testing.T) {
	m := richTUI()
	now := m.now.UnixMilli()
	m.snap.Timers = []protocol.TimerView{
		{ID: "L1", Name: "Newest", Status: "paused", Local: true, CreatedAtMS: now - 1000, RemainingMS: 5000},
		{ID: "a", Name: "Oldest", Status: "paused", CreatedAtMS: now - 2000, RemainingMS: 60000},
	}
	m.snap.FocusID = ""
	if got := m.dashboardTimer(); got == nil || got.ID != "a" {
		t.Fatalf("oldest paused not shown: %+v", got)
	}
	if m.target().ID != "a" {
		t.Fatal("pause/resume target diverged from dashboard")
	}
	m.snap.Timers[0].Status = "running"
	m.snap.Timers[0].DeadlineMS = now + 5000
	if m.dashboardTimer().ID != "L1" {
		t.Fatal("running timer must override paused")
	}
	m.section = timersSection
	m, _ = updated(m, "j")
	if m.selectedID != "a" {
		t.Fatal("ordered timer list selection wrong")
	}
	m.snap.Timers[1].Status = "running"
	m.snap.Timers[1].DeadlineMS = now + 1000
	if m.selectedID != "a" || m.target().ID != "a" {
		t.Fatal("timer selection changed")
	}
}
func TestR65HelpScrollingAndNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := richTUI()
	m.width = 40
	m.height = 12
	m, _ = updated(m, "?")
	if !strings.Contains(renderTUI(m), "TASTENHILFE") {
		t.Fatal("missing help")
	}
	for i := 0; i < 30; i++ {
		m, _ = updated(m, "j")
	}
	if m.helpOffset != helpMaxOffset(m) || !strings.Contains(renderTUI(m), "Ctrl+C") {
		t.Fatal("cannot reach final help entries")
	}
	m, _ = updated(m, "k")
	if m.helpOffset >= helpMaxOffset(m) {
		t.Fatal("help not scrollable up")
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	m = next.(tuiModel)
	if m.helpOffset != 0 {
		t.Fatal("help scroll not clamped after resize")
	}
	m, _ = updated(m, "esc")
	if m.mode != overviewMode {
		t.Fatal("help cannot close")
	}
	if view := renderTUI(m); strings.Contains(view, "\x1b[38") || strings.Contains(view, "\x1b[48") {
		t.Fatal("NO_COLOR emitted explicit color")
	}
}
func TestR65UnsafeNameAndWideClock(t *testing.T) {
	m := sampleTUI()
	m.width = 160
	m.height = 45
	m.snap.Timers[0].Name = "日本語\n\x1b[2J☕"
	m.snap.Timers[0].DeadlineMS = m.now.Add(168 * time.Hour).UnixMilli()
	m.watchID = "2"
	m.mode = watchMode
	view := renderTUI(m)
	assertFrame(t, view, 160, 45)
	if strings.Contains(view, "\x1b[2J") {
		t.Fatal("raw terminal command in name")
	}
}

func TestR65TransientMessage(t *testing.T) {
	m := sampleTUI()
	m.setMessage("Temporary error")
	if !strings.Contains(renderTUI(m), "Temporary error") || !strings.Contains(renderTUI(m), "? Hilfe") {
		t.Fatal("message replaced key hints")
	}
	next, _ := m.Update(pulseMsg(m.now.Add(7 * time.Second)))
	if got := next.(tuiModel).message; got != "" {
		t.Fatalf("message persisted: %q", got)
	}
}
