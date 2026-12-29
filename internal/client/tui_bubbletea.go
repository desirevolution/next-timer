package client

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/desirevolution/next-timer/internal/protocol"
)

// Terminal modes are deliberately local to the client. They never change the
// server's automatic primary timer selection.
type tuiMode uint8

const (
	overviewMode tuiMode = iota
	watchMode
	newMode
	confirmStopMode
	helpMode
)

type tuiSection uint8

const (
	timersSection tuiSection = iota
	favoritesSection
)

type pulseMsg time.Time
type actionMsg struct {
	stayInOverview bool
	err            error
	info           string
	started        *protocol.TimerView
	stopped        bool
}

type tuiModel struct {
	snap           protocol.Snapshot
	remote         protocol.Snapshot
	locals         *localStore
	localOnly      bool
	cliLaunch      bool // timer was created by a direct CLI command; exit instead of showing overview
	now            time.Time
	skew           time.Duration
	width, height  int
	connection     connectionMode
	updates        <-chan snapshotMsg
	resolveWatch   bool
	watchSelector  string
	watchStartedMS int64
	mode           tuiMode
	previousMode   tuiMode
	section        tuiSection
	selectedID     string // empty = follow the server's primary timer
	favoriteIndex  int
	watchID        string // pinned to a specific timer; not the global primary ID
	pendingWatch   bool
	doneName       string
	doneSince      time.Time
	confirmID      string
	confirmName    string
	input          string
	message        string
	exitErr        error
}

func pulse() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return pulseMsg(t) })
}
func (m tuiModel) receiveSnapshot() tea.Cmd {
	if m.updates == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-m.updates
		if !ok {
			return nil
		}
		return msg
	}
}
func (m tuiModel) Init() tea.Cmd { return tea.Batch(pulse(), m.receiveSnapshot()) }

func activeTimers(s protocol.Snapshot) []protocol.TimerView {
	list := make([]protocol.TimerView, 0, len(s.Timers))
	for _, t := range s.Timers {
		if t.Status == "running" || t.Status == "paused" {
			list = append(list, t)
		}
	}
	return list
}
func findTimer(s protocol.Snapshot, id string) *protocol.TimerView {
	for i := range s.Timers {
		if s.Timers[i].ID == id {
			return &s.Timers[i]
		}
	}
	return nil
}
func (m tuiModel) target() *protocol.TimerView {
	if m.mode == watchMode && m.watchID != "" {
		t := findTimer(m.snap, m.watchID)
		if t != nil && (t.Status == "running" || t.Status == "paused") {
			return t
		}
		// A finished/missing watched timer must never cause shortcuts to control
		// a different timer while its end state is being processed.
		return nil
	}
	if m.selectedID != "" && m.mode != watchMode {
		t := findTimer(m.snap, m.selectedID)
		if t != nil && (t.Status == "running" || t.Status == "paused") {
			return t
		}
	}
	return findTimer(m.snap, m.snap.FocusID)
}
func (m tuiModel) remaining(t protocol.TimerView) time.Duration {
	return remaining(t, timerNow(t, m.now, m.skew))
}
func (m tuiModel) serverOnline() bool { return !m.localOnly && m.connection.online() }
func (m tuiModel) awaitingConfirmation(t protocol.TimerView) bool {
	return !t.Local && t.Status == "running" && m.remaining(t) == 0 && !m.serverOnline()
}
func (m tuiModel) connectionLabel() string {
	if m.localOnly {
		return tr("● Nur Client", "● Local only")
	}
	return m.connection.label()
}
func (m tuiModel) control(id, action, delta string) (tuiModel, tea.Cmd) {
	if !isLocalID(id) && !m.serverOnline() {
		m.message = tr("Server offline – Aktion nicht gesendet", "Server offline – action not sent")
		return m, nil
	}
	return m, controlCmd(id, action, delta, m.locals)
}
func (m tuiModel) favorite(t protocol.Template, overview bool) (tuiModel, tea.Cmd) {
	if !t.BrowserOnly && !m.serverOnline() {
		m.message = tr("Server offline – Favorit nicht gestartet", "Server offline – favorite not started")
		return m, nil
	}
	return m, startFavoriteCmd(t, m.locals, false, overview)
}
func (m tuiModel) create(input string, overview bool) (tuiModel, tea.Cmd) {
	if !m.serverOnline() && !m.localOnly && !strings.HasPrefix(strings.TrimSpace(input), "!") {
		parsed, err := protocol.ParseQuickInput(input)
		if err == nil && parsed.Shortcut != "" {
			if t, e := favoriteBySelector(m.snap.Templates, "#"+parsed.Shortcut); e == nil && t.BrowserOnly {
				return m, startFavoriteCmd(*t, m.locals, false, overview)
			}
		}
		m.message = tr("Server offline – ! vor der Dauer startet lokal", "Server offline – prefix duration with ! to start locally")
		return m, nil
	}
	return m, createCmd(input, m.snap.Templates, m.locals, m.localOnly, overview)
}

func controlCmd(id, action, delta string, locals *localStore) tea.Cmd {
	return func() tea.Msg {
		if isLocalID(id) && locals != nil {
			return actionMsg{err: locals.control(id, action, delta), info: action, stopped: action == "stop"}
		}
		var payload any
		if action == "adjust" {
			payload = map[string]string{"delta": delta}
		}
		err := request("POST", "/api/timers/"+url.PathEscape(id)+"/"+action, payload, nil)
		return actionMsg{err: err, info: action, stopped: action == "stop"}
	}
}
func startFavoriteCmd(tmpl protocol.Template, locals *localStore, forceLocal, stayInOverview bool) tea.Cmd {
	return func() tea.Msg {
		if tmpl.BrowserOnly || forceLocal {
			if locals == nil {
				return actionMsg{err: errors.New(tr("lokale Timer nicht verfügbar", "Local timers unavailable"))}
			}
			d, err := parseDuration(tmpl.Duration)
			if err != nil {
				return actionMsg{err: err}
			}
			t := locals.create(d, tmpl.Name)
			return actionMsg{info: tr("Lokaler Favorit gestartet", "Local favorite started"), started: &t, stayInOverview: stayInOverview}
		}
		var t protocol.TimerView
		err := request("POST", "/api/timers", map[string]string{"template_id": tmpl.ID}, &t)
		return actionMsg{err: err, info: tr("Favorit gestartet", "Favorite started"), started: &t, stayInOverview: stayInOverview}
	}
}
func repeatCmd(locals *localStore, localOnly bool) tea.Cmd {
	return func() tea.Msg {
		if localOnly {
			if locals == nil {
				return actionMsg{err: errors.New(tr("Lokale Timer nicht verfügbar", "Local timers unavailable"))}
			}
			last := locals.completed()
			if last == nil {
				return actionMsg{err: errors.New(tr("Noch kein beendeter Timer vorhanden", "No completed timer yet"))}
			}
			duration, err := time.ParseDuration(last.Duration)
			if err != nil {
				return actionMsg{err: err}
			}
			started := locals.create(duration, last.Name)
			return actionMsg{info: tr("Letzten Timer wiederholt", "Repeated last timer"), started: &started}
		}
		var started protocol.TimerView
		err := request("POST", "/api/repeat", nil, &started)
		return actionMsg{err: err, info: tr("Letzten Timer wiederholt", "Repeated last timer"), started: &started}
	}
}

func createCmd(input string, templates []protocol.Template, locals *localStore, localOnly, overview bool) tea.Cmd {
	input = strings.TrimSpace(input)
	forceLocal := localOnly || strings.HasPrefix(input, "!")
	input = strings.TrimSpace(strings.TrimPrefix(input, "!"))
	parsed, err := protocol.ParseQuickInput(input)
	if err != nil {
		return func() tea.Msg { return actionMsg{err: err} }
	}
	if parsed.Shortcut != "" {
		if forceLocal {
			return func() tea.Msg {
				return actionMsg{err: errors.New(tr("Lokale Eingabe benötigt eine explizite Dauer", "Local input requires an explicit duration"))}
			}
		}
		favorite, err := favoriteBySelector(templates, "#"+parsed.Shortcut)
		if err != nil {
			return func() tea.Msg { return actionMsg{err: err} }
		}
		return startFavoriteCmd(*favorite, locals, false, overview)
	}
	return func() tea.Msg {
		if forceLocal {
			if locals == nil {
				return actionMsg{err: errors.New(tr("lokale Timer nicht verfügbar", "Local timers unavailable"))}
			}
			t := locals.create(parsed.Duration, parsed.Name)
			return actionMsg{info: tr("Lokaler Timer gestartet", "Local timer started"), started: &t, stayInOverview: overview}
		}
		var t protocol.TimerView
		err := request("POST", "/api/timers", map[string]string{"duration": parsed.Duration.String(), "name": parsed.Name}, &t)
		return actionMsg{err: err, info: tr("Timer gestartet", "Timer started"), started: &t, stayInOverview: overview}
	}
}

func (m tuiModel) newWatch(id string) tuiModel {
	m.mode = watchMode
	m.watchID = id
	m.doneName = ""
	m.doneSince = time.Time{}
	m.pendingWatch = findTimer(m.snap, id) == nil
	m.watchStartedMS = 0
	m.selectedID = ""
	return m
}

func (m tuiModel) refreshLocal() tuiModel {
	if m.locals != nil {
		m.snap = mergeLocal(m.remote, m.locals.snapshot(), m.now, m.skew)
		if m.localOnly {
			m.snap.LastFinished = m.locals.completed()
		}
	}
	return m
}
func (m tuiModel) handleSnapshot(s protocol.Snapshot) tuiModel {
	m.remote = s
	m.snap = s
	m = m.refreshLocal()
	if m.resolveWatch {
		m.resolveWatch = false
		t, err := mainTimer(s, m.watchSelector, false)
		if err != nil {
			m.exitErr = err
			return m
		}
		m = m.newWatch(t.ID)
	}
	if m.selectedID != "" {
		if t := findTimer(m.snap, m.selectedID); t == nil || (t.Status != "running" && t.Status != "paused") {
			m.selectedID = ""
		}
	}
	if m.favoriteIndex >= len(s.Templates) {
		m.favoriteIndex = max(0, len(s.Templates)-1)
	}
	return m.checkWatched(true)
}

// A missing timer is not an elapsed timer. Only an explicit finished state
// drives the completion display; a fresh snapshot can establish removal.
func (m tuiModel) checkWatched(freshRemote bool) tuiModel {
	if m.mode != watchMode || m.watchID == "" || !m.doneSince.IsZero() {
		return m
	}
	t := findTimer(m.snap, m.watchID)
	if t != nil {
		m.pendingWatch = false
		if t.Status == "finished" && !m.cliLaunch {
			m.doneName = t.Name
			m.doneSince = time.Now()
		}
		return m
	}
	if !isLocalID(m.watchID) && !freshRemote && !(m.serverOnline() && !m.pendingWatch) {
		return m
	}
	if m.pendingWatch {
		if isLocalID(m.watchID) {
			return m
		}
		// A snapshot from before the acknowledged start may arrive first.
		if m.watchStartedMS != 0 && m.remote.ServerNowMS <= m.watchStartedMS {
			return m
		}
	}
	m.pendingWatch = false
	m.message = tr("Timer nicht mehr vorhanden – Abschluss unbekannt", "Timer no longer present – completion unknown")
	if m.cliLaunch {
		m.exitErr = errors.New(m.message)
		return m
	}
	m.mode = overviewMode
	m.watchID = ""
	return m
}

// Attached CLI launches close as soon as the server confirms completion (or
// the local timer reaches finished). Do not quit based solely on a locally
// calculated zero: the server may not yet have emitted its finish webhook,
// and the owned-timer cleanup would otherwise cancel the timer prematurely.
func (m tuiModel) attachedTimerFinished() bool {
	if !m.cliLaunch || m.mode != watchMode || m.watchID == "" || m.pendingWatch {
		return false
	}
	t := findTimer(m.snap, m.watchID)
	return (t == nil && m.exitErr != nil) || (t != nil && (t.Status == "finished" || t.Status == "stopped"))
}

func (m tuiModel) advanceAfterDone() tuiModel {
	if m.mode != watchMode || m.doneSince.IsZero() || time.Since(m.doneSince) < 2500*time.Millisecond {
		return m
	}
	if m.cliLaunch {
		return m // CLI sessions quit immediately on the finished snapshot.
	}
	if m.snap.FocusID != "" && m.snap.FocusID != m.watchID {
		return m.newWatch(m.snap.FocusID)
	}
	m.mode = overviewMode
	m.watchID = ""
	m.doneSince = time.Time{}
	m.doneName = ""
	return m
}

func (m tuiModel) moveSelection(delta int) tuiModel {
	if m.section == favoritesSection {
		if len(m.snap.Templates) > 0 {
			m.favoriteIndex = (m.favoriteIndex + delta + len(m.snap.Templates)) % len(m.snap.Templates)
		}
		return m
	}
	active := activeTimers(m.snap)
	if len(active) == 0 {
		m.selectedID = ""
		return m
	}
	index := -1
	if m.selectedID != "" {
		for i, t := range active {
			if t.ID == m.selectedID {
				index = i
				break
			}
		}
	}
	if index < 0 {
		for i, t := range active {
			if t.ID == m.snap.FocusID {
				index = i
				break
			}
		}
	}
	if index < 0 {
		index = 0
	}
	m.selectedID = active[(index+delta+len(active))%len(active)].ID
	return m
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch x := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = x.Width, x.Height
	case snapshotMsg:
		if x.mode.online() && !m.connection.online() && strings.HasPrefix(m.message, "Server offline") {
			m.message = ""
		}
		m.connection = x.mode
		if !x.statusOnly && x.err == nil {
			if x.snap.ServerNowMS != 0 {
				m.skew = x.skew()
			}
			m.now = time.Now()
			m = m.handleSnapshot(x.snap)
		} else if x.err != nil && x.mode == connLive {
			m.connection = connOffline
		}
		if m.exitErr != nil || m.attachedTimerFinished() {
			return m, tea.Quit
		}
		return m, m.receiveSnapshot()
	case pulseMsg:
		m.now = time.Time(x)
		m = m.refreshLocal().checkWatched(false)
		if m.attachedTimerFinished() {
			return m, tea.Quit
		}
		m = m.advanceAfterDone()
		return m, pulse()
	case actionMsg:
		if x.err != nil {
			m.message = ErrorText(x.err)
		} else {
			m.message = ""
			m = m.refreshLocal()
			if x.started != nil {
				if x.stayInOverview {
					m.mode = overviewMode
					m.watchID = ""
					m.pendingWatch = false
				} else {
					m = m.newWatch(x.started.ID)
					m.watchStartedMS = x.started.CreatedAtMS
				}
			}
			if x.stopped && m.cliLaunch {
				return m, tea.Quit
			}
			if x.stopped {
				m.mode = overviewMode
				m.watchID = ""
				m.selectedID = ""
				m.doneSince = time.Time{}
			}
		}
		return m, nil
	case tea.KeyPressMsg:
		key := x.String()
		// String() prefers printable Text even when Alt/Ctrl is pressed.
		// Match modified commands by keystroke; the new-timer editor still
		// appends Text for ordinary input (including AltGr characters).
		if x.Key().Mod&(tea.ModAlt|tea.ModCtrl) != 0 {
			key = x.Keystroke()
		}
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case confirmStopMode:
			switch key {
			case "esc", "n":
				m.mode = m.previousMode
				m.confirmID = ""
				m.confirmName = ""
			case "enter", "y":
				id := m.confirmID
				m.mode = m.previousMode
				m.confirmID, m.confirmName = "", ""
				if id != "" {
					return m.control(id, "stop", "")
				}
			}
			return m, nil
		case newMode:
			switch key {
			case "esc":
				m.mode = overviewMode
				m.input = ""
			case "enter", "alt+enter":
				entry := m.input
				m.mode, m.input = overviewMode, ""
				return m.create(entry, key == "alt+enter")
			case "backspace":
				if len(m.input) > 0 {
					_, n := utf8.DecodeLastRuneInString(m.input)
					m.input = m.input[:len(m.input)-n]
				}
			default:
				m.input += x.Key().Text
			}
			return m, nil
		case helpMode:
			if key == "esc" || key == "?" || key == "q" {
				m.mode = m.previousMode
			}
			return m, nil
		}
		if key == "q" {
			return m, tea.Quit
		}
		if key == "?" {
			m.previousMode = m.mode
			m.mode = helpMode
			return m, nil
		}
		if key == "esc" {
			if m.cliLaunch {
				return m, tea.Quit
			}
			if m.mode == watchMode {
				m.mode = overviewMode
				m.watchID = ""
				m.doneSince = time.Time{}
			} else {
				m.selectedID = ""
			}
			return m, nil
		}
		// In fullscreen, Esc/q/Ctrl+C already exit the client. For an
		// attached timer the normal exit policy stops it by default.
		// The stop-confirmation shortcut remains available in the dashboard.
		if key == "x" && m.mode != watchMode {
			if t := m.target(); t != nil && (t.Status == "running" || t.Status == "paused") {
				if !t.Local && !m.serverOnline() {
					m.message = tr("Server offline – Aktion nicht gesendet", "Server offline – action not sent")
					return m, nil
				}
				m.previousMode = m.mode
				m.mode = confirmStopMode
				m.confirmID, m.confirmName = t.ID, t.Name
			}
			return m, nil
		}
		if key == "space" || key == "p" || key == "+" || key == "=" || key == "-" {
			if t := m.target(); t != nil {
				switch key {
				case "space", "p":
					if t.Status == "running" {
						return m.control(t.ID, "pause", "")
					}
					if t.Status == "paused" {
						return m.control(t.ID, "resume", "")
					}
				case "+", "=":
					return m.control(t.ID, "adjust", "+1m")
				case "-":
					return m.control(t.ID, "adjust", "-1m")
				}
			}
			return m, nil
		}
		if key == "n" && !m.cliLaunch {
			m.mode = newMode
			m.input = ""
			return m, nil
		}
		if key == "r" && !m.cliLaunch {
			// Repeats from the shared server in connected mode; from the
			// process-local completion state in standalone TUI mode.
			if !m.localOnly && !m.serverOnline() {
				m.message = tr("Server offline – Wiederholen nicht gesendet", "Server offline – repeat not sent")
				return m, nil
			}
			return m, repeatCmd(m.locals, m.localOnly)
		}
		if m.mode == watchMode {
			return m, nil
		}
		shortcut := key
		stay := false
		if strings.HasPrefix(shortcut, "alt+") {
			shortcut = strings.TrimPrefix(shortcut, "alt+")
			stay = true
		}
		if len(shortcut) == 1 && shortcut[0] >= '0' && shortcut[0] <= '9' {
			if m.localOnly {
				m.message = tr("Keine Serverfavoriten im lokalen Modus", "No server favorites in local mode")
				return m, nil
			}
			favorite, err := favoriteBySelector(m.snap.Templates, "#"+shortcut)
			if err != nil {
				m.message = ErrorText(err)
				return m, nil
			}
			return m.favorite(*favorite, stay)
		}
		switch key {
		case "tab":
			if m.section == timersSection {
				m.section = favoritesSection
				m.selectedID = ""
			} else {
				m.section = timersSection
			}
		case "up", "k":
			m = m.moveSelection(-1)
		case "down", "j":
			m = m.moveSelection(1)
		case "w":
			if t := m.target(); t != nil {
				m = m.newWatch(t.ID)
			}
		case "enter", "alt+enter":
			if m.section == favoritesSection {
				if m.favoriteIndex < len(m.snap.Templates) {
					return m.favorite(m.snap.Templates[m.favoriteIndex], key == "alt+enter")
				}
			} else if t := m.target(); t != nil {
				m = m.newWatch(t.ID)
			}
		}
	}
	return m, nil
}

func (m tuiModel) View() tea.View {
	v := tea.NewView(renderTUI(m))
	v.AltScreen = true
	return v
}

func drawTimer(b *strings.Builder, t protocol.TimerView, now time.Time, width int, large bool) {
	remainingDuration := remaining(t, now)
	clock := formatClock(remainingDuration)
	urgent := t.Status == "running" && remainingDuration <= 10*time.Second
	colorStart, colorEnd := "", ""
	if urgent {
		colorStart, colorEnd = "\x1b[1;31m", "\x1b[0m"
	}
	label := tr("HAUPTTIMER", "MAIN TIMER")
	if large {
		label = "COUNTDOWN"
	}
	b.WriteString(fmt.Sprintf("  %s · %s%s  [#%s]\n\n", label, "", t.Name, t.ID))
	if width >= len([]rune(clock))*6+8 && (large || width > 65) {
		b.WriteString(colorStart)
		for _, line := range strings.Split(largeClockAdaptive(clock, width-4, 11), "\n") {
			b.WriteString("  " + line + "\n")
		}
		b.WriteString(colorEnd)
	} else {
		b.WriteString("  " + colorStart + clock + colorEnd + "\n")
	}
	frac := 0.0
	if t.DurationMS > 0 {
		frac = 1 - float64(remainingDuration.Milliseconds())/float64(t.DurationMS)
	}
	b.WriteString("\n  " + colorStart + progressBar(frac, min(max(8, width-8), 50)) + colorEnd + "\n")
	if t.Status == "paused" {
		b.WriteString(tr("  PAUSIERT\n", "  PAUSED\n"))
	}
}
func shortName(name string, limit int) string {
	r := []rune(strings.TrimSpace(name))
	if len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return string(r)
}

// runTUIConfigured never stops timers in a normal dashboard or watch session.
// Only direct CLI launches opt in to the owned-timer lifecycle.
func runTUIConfigured(id string, locals *localStore, localOnly, cliLaunch bool, watchSelector ...string) error {
	if locals == nil {
		locals = &localStore{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := tuiModel{locals: locals, localOnly: localOnly, cliLaunch: cliLaunch, now: time.Now(),
		width: 80, height: 30, section: favoritesSection, connection: connConnecting}
	m = m.refreshLocal()
	if !localOnly {
		m.updates = liveSnapshots(ctx, defaultLiveTiming)
	}
	if id != "" {
		m = m.newWatch(id)
	}
	if len(watchSelector) > 0 {
		m.resolveWatch = true
		m.watchSelector = watchSelector[0]
	}
	final, err := tea.NewProgram(m).Run()
	// Stop and join the background transport before any owned-timer cleanup.
	cancel()
	if m.updates != nil {
		for range m.updates {
		}
	}
	if err != nil {
		return err
	}
	if m2, ok := final.(tuiModel); ok && m2.exitErr != nil {
		return m2.exitErr
	}
	return nil
}

func runTUIAttached(id string, keepRunning bool) error {
	return runAttachedSession(id, keepRunning, func() error {
		return runTUIConfigured(id, nil, false, true)
	})
}

func runTUIWithID(id string) error      { return runTUIConfigured(id, nil, false, false) }
func runTUI() error                     { return runTUIWithID("") }
func runTUIWatch(selector string) error { return runTUIConfigured("", nil, false, false, selector) }
func runTUILocal(duration time.Duration, name string, focus bool) error {
	locals := &localStore{}
	id := ""
	if duration > 0 {
		t := locals.create(duration, name)
		if focus {
			id = t.ID
		}
	}
	return runTUIConfigured(id, locals, true, false)
}
func runTUILocalAttached(duration time.Duration, name string) error {
	locals := &localStore{}
	t := locals.create(duration, name)
	return runTUIConfigured(t.ID, locals, true, true)
}
func runTUIOverview() error { return runTUIConfigured("", nil, false, false) }
