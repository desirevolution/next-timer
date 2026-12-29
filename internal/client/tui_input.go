package client

import (
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/desirevolution/next-timer/internal/protocol"
)

func withoutTimer(list []protocol.TimerView, id string) []protocol.TimerView {
	out := make([]protocol.TimerView, 0, len(list))
	for _, t := range list {
		if t.ID != id {
			out = append(out, t)
		}
	}
	return out
}

type startPlan struct {
	protocol.QuickInput
	local      bool
	templateID string
}

func favoritePlan(t protocol.Template) (startPlan, error) {
	d, err := parseDuration(t.Duration)
	return startPlan{QuickInput: protocol.QuickInput{Name: t.Name, Duration: d}, local: t.BrowserOnly, templateID: t.ID}, err
}

// One parsing and resolution path is shared by preview, Enter and shortcuts.
func (m tuiModel) planStart(input string) (startPlan, error) {
	input = strings.TrimSpace(input)
	// Recall a structured start exactly when it has not been edited.
	// A timer name such as "2m Break" must not become extra duration.
	if m.mode == newMode && m.historyIndex >= 0 && m.historyIndex < len(m.history) {
		r := m.history[m.historyIndex]
		if input == m.historyText(r) {
			d, err := parseDuration(r.Duration)
			plan := startPlan{QuickInput: protocol.QuickInput{Name: r.Name, Duration: d}, local: m.localOnly || r.BrowserOnly}
			if err != nil {
				return plan, err
			}
			return plan, m.validateStart(plan)
		}
	}
	local := m.localOnly || strings.HasPrefix(input, "!")
	q, err := protocol.ParseQuickInput(strings.TrimSpace(strings.TrimPrefix(input, "!")))
	if err != nil {
		return startPlan{}, err
	}
	plan := startPlan{QuickInput: q, local: local}
	if q.Shortcut != "" {
		if local {
			return plan, errors.New(tr("Lokale Eingabe benötigt eine explizite Dauer", "Local input requires an explicit duration"))
		}
		t, err := favoriteBySelector(m.snap.Templates, "#"+q.Shortcut)
		if err != nil {
			return plan, err
		}
		plan, err = favoritePlan(*t)
		if err != nil {
			return plan, err
		}
	}
	if plan.Name == "" {
		plan.Name = "Timer"
	}
	return plan, m.validateStart(plan)
}
func (m tuiModel) validateStart(plan startPlan) error {
	if plan.local && m.locals == nil {
		return errors.New(tr("Lokale Timer nicht verfügbar", "Local timers unavailable"))
	}
	if !plan.local && !m.serverOnline() {
		return errors.New(tr("Server offline – ! für lokale Timer", "Server offline – ! for local timers"))
	}
	return nil
}
func (m tuiModel) startPreview() (protocol.QuickInput, bool, error) {
	plan, err := m.planStart(m.input)
	return plan.QuickInput, plan.local, err
}

func (m *tuiModel) rememberStart(t protocol.TimerView) {
	if !t.Local {
		return
	}
	m.localHistory = append(append([]protocol.RecentTimer(nil), m.localHistory...), protocol.RecentTimer{Name: t.Name, Duration: (time.Duration(t.DurationMS) * time.Millisecond).String(), BrowserOnly: true, StartedAtMS: t.CreatedAtMS})
	if len(m.localHistory) > 5 {
		m.localHistory = m.localHistory[len(m.localHistory)-5:]
	}
}
func (m tuiModel) startHistory() []protocol.RecentTimer {
	items := append([]protocol.RecentTimer(nil), m.snap.Recent...)
	for i := range items {
		if !items[i].BrowserOnly {
			items[i].StartedAtMS -= m.skew.Milliseconds()
		}
	}
	items = append(items, m.localHistory...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].StartedAtMS > items[j].StartedAtMS })
	return items[:min(5, len(items))]
}

func (m tuiModel) historyText(r protocol.RecentTimer) string {
	prefix := ""
	if r.BrowserOnly && !m.localOnly {
		prefix = "!"
	}
	return strings.TrimSpace(prefix + r.Duration + " " + r.Name)
}

// The signed amount is validated independently of the changing countdown.
func signedDelta(input string) (time.Duration, error) {
	input = strings.TrimSpace(input)
	if len(input) < 2 || (input[0] != '+' && input[0] != '-') {
		return 0, errors.New(tr("Vorzeichen + oder − erforderlich", "Sign + or - required"))
	}
	magnitude := strings.Join(strings.Fields(input[1:]), "")
	if strings.HasPrefix(magnitude, "+") || strings.HasPrefix(magnitude, "-") {
		return 0, errors.New(tr("Nur ein Vorzeichen erlaubt", "Only one sign allowed"))
	}
	d, err := parseDuration(magnitude)
	if input[0] == '-' {
		d = -d
	}
	return d, err
}

func (m tuiModel) adjustmentPreview() (time.Duration, time.Duration, time.Duration, error) {
	t := findTimer(m.snap, m.adjustID)
	if t == nil || (t.Status != "running" && t.Status != "paused") || (t.Status == "running" && m.remaining(*t) <= 0) {
		return 0, 0, 0, errors.New(tr("Timer nicht mehr aktiv", "Timer no longer active"))
	}
	if !t.Local && !m.serverOnline() {
		return 0, 0, 0, errors.New(tr("Server offline – Aktion nicht gesendet", "Server offline – action not sent"))
	}
	old := m.remaining(*t)
	d, err := signedDelta(m.input)
	if err != nil {
		return old, 0, 0, err
	}
	next := old + d
	total := time.Duration(t.DurationMS)*time.Millisecond + d
	if next > 0 && (next > 168*time.Hour || total > 168*time.Hour || total < time.Second) {
		return old, next, d, errors.New(tr("Dauer muss zwischen 1s und 168h liegen", "Duration must be between 1s and 168h"))
	}
	return old, max(0, next), d, nil
}
func (m tuiModel) editInput(key, text string) (tuiModel, tea.Cmd) {
	switch key {
	case "esc":
		m.mode, m.input = m.previousMode, ""
	case "enter", "alt+enter":
		if m.mode == adjustMode {
			if key != "enter" {
				return m, nil
			}
			_, _, d, err := m.adjustmentPreview()
			if err != nil {
				return m, nil
			}
			id := m.adjustID
			m.mode, m.input = m.previousMode, ""
			return m.control(id, "adjust", d.String())
		}
		plan, err := m.planStart(m.input)
		if err != nil {
			return m, nil
		}
		m.mode, m.input = m.previousMode, ""
		return m, plan.command(m.locals, key == "alt+enter")
	case "up", "down":
		if m.mode != newMode {
			return m, nil
		}
		if key == "up" && m.historyIndex+1 < len(m.history) {
			if m.historyIndex == -1 {
				m.draft = m.input
			}
			m.historyIndex++
			m.input = m.historyText(m.history[m.historyIndex])
		} else if key == "down" && m.historyIndex >= 0 {
			m.historyIndex--
			if m.historyIndex < 0 {
				m.input = m.draft
			} else {
				m.input = m.historyText(m.history[m.historyIndex])
			}
		}
	case "backspace":
		if len(m.input) > 0 {
			_, n := utf8.DecodeLastRuneInString(m.input)
			m.input = m.input[:len(m.input)-n]
		}
	default:
		m.input += text
	}
	return m, nil
}
