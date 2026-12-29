package client

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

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
	adjustMode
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
	targetID       string
}

type tuiModel struct {
	stoppingID           string
	snap                 protocol.Snapshot
	remote               protocol.Snapshot
	locals               *localStore
	localOnly            bool
	cliLaunch            bool // timer was created by a direct CLI command; exit instead of showing overview
	now                  time.Time
	skew                 time.Duration
	width, height        int
	connection           connectionMode
	updates              <-chan snapshotMsg
	resolveWatch         bool
	watchSelector        string
	watchStartedMS       int64
	mode                 tuiMode
	previousMode         tuiMode
	section              tuiSection
	selectedID           string // empty = follow the server's primary timer
	favoriteIndex        int
	watchID              string // pinned to a specific timer; not the global primary ID
	pendingWatch         bool
	doneName             string
	doneID               string
	adjustID, adjustName string
	history              []string
	historyIndex         int
	draft                string
	localHistory         []protocol.RecentTimer
	doneSince            time.Time
	confirmID            string
	confirmName          string
	input                string
	message              string
	messageUntil         time.Time
	exitErr              error
	helpOffset           int
	lightBackground      bool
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
func (m tuiModel) Init() tea.Cmd {
	if _, off := os.LookupEnv("NO_COLOR"); off {
		return tea.Batch(pulse(), m.receiveSnapshot())
	}
	return tea.Batch(pulse(), m.receiveSnapshot(), tea.RequestBackgroundColor)
}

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
	if m.cliLaunch || m.pendingWatch || !m.doneSince.IsZero() {
		return m.dashboardTimer()
	}
	if m.selectedID != "" && m.mode != watchMode {
		t := findTimer(m.snap, m.selectedID)
		if t != nil && (t.Status == "running" || t.Status == "paused") {
			return t
		}
	}
	return m.dashboardTimer()
}
func (m tuiModel) remaining(t protocol.TimerView) time.Duration {
	return remaining(t, timerNow(t, m.now, m.skew))
}

// Keep transient errors separate from contextual key hints. The connection
// indicator itself persists until the live connection changes.
func (m *tuiModel) setMessage(message string) {
	m.message = message
	if message == "" {
		m.messageUntil = time.Time{}
		return
	}
	m.messageUntil = m.now.Add(6 * time.Second)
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
		m.setMessage(tr("Server offline – Aktion nicht gesendet", "Server offline – action not sent"))
		return m, nil
	}
	if action == "stop" {
		if m.stoppingID != "" {
			return m, nil
		}
		m.stoppingID = id
	}
	return m, controlCmd(id, action, delta, m.locals)
}
func (m tuiModel) favorite(t protocol.Template, overview bool) (tuiModel, tea.Cmd) {
	if !t.BrowserOnly && !m.serverOnline() {
		m.setMessage(tr("Server offline – Favorit nicht gestartet", "Server offline – favorite not started"))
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
		m.setMessage(tr("Server offline – ! vor der Dauer startet lokal", "Server offline – prefix duration with ! to start locally"))
		return m, nil
	}
	return m, createCmd(input, m.snap.Templates, m.locals, m.localOnly, overview)
}

func controlCmd(id, action, delta string, locals *localStore) tea.Cmd {
	return func() tea.Msg {
		if isLocalID(id) && locals != nil {
			return actionMsg{err: locals.control(id, action, delta), info: action, stopped: action == "stop", targetID: id}
		}
		var payload any
		if action == "adjust" {
			payload = map[string]string{"delta": delta}
		}
		err := request("POST", "/api/timers/"+url.PathEscape(id)+"/"+action, payload, nil)
		return actionMsg{err: err, info: action, stopped: action == "stop", targetID: id}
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
	m.doneID = ""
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
	oldFavorite := m.selectedFavorite()
	old := m.snap
	main := m.dashboardTimer()
	m.remote = s
	m.snap = s
	m = m.refreshLocal()
	if m.resolveWatch {
		m.resolveWatch = false
		if m.watchSelector == "" {
			m.mode = watchMode
		} else {
			t, err := mainTimer(s, m.watchSelector, false)
			if err != nil {
				m.exitErr = err
				return m
			}
			m = m.newWatch(t.ID)
		}
	}
	if m.selectedID != "" {
		if t := findTimer(m.snap, m.selectedID); t == nil || (t.Status != "running" && t.Status != "paused") {
			m.selectedID = ""
		}
	}
	m.favoriteIndex = max(0, min(m.favoriteIndex, len(s.Templates)-1))
	if oldFavorite != nil {
		for i, t := range m.favorites() {
			if t.ID == oldFavorite.ID {
				m.favoriteIndex = i
				break
			}
		}
	}
	return m.observeFinishes(old, main).checkWatched(true)
}

// A missing timer is not an elapsed timer. Only an explicit finished state
// drives the completion display; a fresh snapshot can establish removal.
func (m tuiModel) checkWatched(freshRemote bool) tuiModel {
	if m.watchID == "" || m.watchID == m.stoppingID || !m.doneSince.IsZero() {
		return m
	}
	t := findTimer(m.snap, m.watchID)
	if t != nil {
		m.pendingWatch = false
		if t.Status == "finished" && !m.cliLaunch {
			m.doneName = t.Name
			m.doneID = t.ID
			m.doneSince = m.now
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
	m.setMessage(tr("Timer nicht mehr vorhanden – Abschluss unbekannt", "Timer no longer present – completion unknown"))
	if m.cliLaunch {
		m.exitErr = errors.New(m.message)
		return m
	}
	m.watchID = ""
	if m.mode == watchMode {
		m.mode = overviewMode
	}
	return m
}

// Attached CLI launches close as soon as the server confirms completion (or
// the local timer reaches finished). Do not quit based solely on a locally
// calculated zero: the server may not yet have emitted its finish webhook,
// and the owned-timer cleanup would otherwise cancel the timer prematurely.
func (m tuiModel) attachedTimerFinished() bool {
	if !m.cliLaunch || m.watchID == "" || m.pendingWatch || m.watchID == m.stoppingID {
		return false
	}
	t := findTimer(m.snap, m.watchID)
	return (t == nil && m.exitErr != nil) || (t != nil && (t.Status == "finished" || t.Status == "stopped"))
}

func (m tuiModel) observeFinishes(old protocol.Snapshot, main *protocol.TimerView) tuiModel {
	var others []string
	for _, t := range m.snap.Timers {
		if t.Status != "finished" {
			continue
		}
		prev := findTimer(old, t.ID)
		if prev == nil || prev.Status == "finished" {
			continue
		}
		if !m.cliLaunch && main != nil && t.ID == main.ID && m.doneSince.IsZero() {
			m.doneID, m.doneName, m.doneSince = t.ID, t.Name, m.now
		} else if !m.cliLaunch {
			others = append(others, t.Name)
		}
	}
	if len(others) > 0 {
		m.setMessage(tr("Fertig: ", "Finished: ") + strings.Join(others, ", "))
	}
	return m
}

func (m tuiModel) advanceAfterDone() tuiModel {
	if m.cliLaunch || m.doneSince.IsZero() || m.now.Sub(m.doneSince) < 3*time.Second {
		return m
	}
	if m.watchID == m.doneID || m.doneID == "" {
		m.watchID = ""
	}
	m.doneSince, m.doneName, m.doneID = time.Time{}, "", ""
	if m.mode == watchMode && m.dashboardTimer() == nil {
		m.mode = overviewMode
	}
	return m
}

func (m tuiModel) cycleFocus(delta int) tuiModel {
	list := m.orderedTimers()
	if len(list) == 0 {
		return m
	}
	i := 0
	if t := m.dashboardTimer(); t != nil {
		for j, v := range list {
			if v.ID == t.ID {
				i = j
				break
			}
		}
	} else if delta > 0 {
		i = -1
	}
	mode := m.mode
	m = m.newWatch(list[(i+delta+len(list))%len(list)].ID)
	m.mode = mode
	return m
}

func (m tuiModel) moveSelection(delta int) tuiModel {
	if m.section == favoritesSection {
		if len(m.snap.Templates) > 0 {
			m.favoriteIndex = (m.favoriteIndex + delta + len(m.snap.Templates)) % len(m.snap.Templates)
		}
		return m
	}
	active := m.orderedTimers()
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
		index = 0
		if t := m.dashboardTimer(); t != nil {
			for i, v := range active {
				if v.ID == t.ID {
					index = i
					break
				}
			}
		}
	}
	m.selectedID = active[(index+delta+len(active))%len(active)].ID
	return m
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch x := msg.(type) {
	case tea.BackgroundColorMsg:
		m.lightBackground = !x.IsDark()
	case tea.WindowSizeMsg:
		m.width, m.height = x.Width, x.Height
		if m.mode == helpMode {
			m.helpOffset = min(m.helpOffset, helpMaxOffset(m))
		}
	case snapshotMsg:
		if x.mode.online() && !m.connection.online() && strings.HasPrefix(m.message, "Server offline") {
			m.setMessage("")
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
		if !m.messageUntil.IsZero() && !m.now.Before(m.messageUntil) {
			m.setMessage("")
		}
		old, main := m.snap, m.dashboardTimer()
		m = m.refreshLocal().observeFinishes(old, main).checkWatched(false)
		if m.attachedTimerFinished() {
			return m, tea.Quit
		}
		m = m.advanceAfterDone()
		return m, pulse()
	case actionMsg:
		if x.stopped && x.targetID == m.stoppingID {
			m.stoppingID = ""
		}
		if x.err != nil {
			m.setMessage(ErrorText(x.err))
		} else {
			m.setMessage("")
			old, main := m.snap, m.dashboardTimer()
			m = m.refreshLocal().observeFinishes(old, main)
			if x.started != nil {
				m.rememberStart(*x.started)
				mode := m.mode
				m = m.newWatch(x.started.ID)
				m.watchStartedMS = x.started.CreatedAtMS
				if x.stayInOverview {
					m.mode = overviewMode
				}
				if mode != overviewMode && mode != watchMode {
					m.previousMode, m.mode = m.mode, mode
				}
			}
			if x.stopped && m.cliLaunch && x.targetID == m.watchID {
				return m, tea.Quit
			}
			if x.stopped {
				if m.watchID == x.targetID {
					m.watchID = ""
					m.pendingWatch = false
				}
				if m.selectedID == x.targetID {
					m.selectedID = ""
				}
				m.snap.Timers = withoutTimer(m.snap.Timers, x.targetID)
				m.remote.Timers = withoutTimer(m.remote.Timers, x.targetID)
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
				if t := findTimer(m.snap, id); t != nil && (t.Status == "running" || t.Status == "paused") {
					return m.control(id, "stop", "")
				}
				m.setMessage(tr("Timer nicht mehr aktiv", "Timer no longer active"))
			}
			return m, nil
		case newMode, adjustMode:
			return m.editInput(key, x.Key().Text)

		case helpMode:
			switch key {
			case "esc", "?", "q":
				m.mode = m.previousMode
			case "up", "k":
				m.helpOffset = max(0, m.helpOffset-1)
			case "down", "j":
				m.helpOffset = min(helpMaxOffset(m), m.helpOffset+1)
			case "home":
				m.helpOffset = 0
			case "end":
				m.helpOffset = helpMaxOffset(m)
			case "pgup", "pageup":
				m.helpOffset = max(0, m.helpOffset-helpPageSize(m))
			case "pgdown", "pagedown":
				m.helpOffset = min(helpMaxOffset(m), m.helpOffset+helpPageSize(m))
			}
			return m, nil
		}
		if key == "q" {
			return m, tea.Quit
		}
		if key == "?" {
			m.previousMode = m.mode
			m.mode = helpMode
			m.helpOffset = 0
			return m, nil
		}
		if key == "esc" {
			if m.cliLaunch {
				return m, tea.Quit
			}
			if m.mode == watchMode {
				m.mode = overviewMode
			} else {
				m.selectedID = ""
			}
			return m, nil
		}
		if key == "f" {
			if m.mode == watchMode {
				m.mode = overviewMode
			} else {
				m.mode = watchMode
			}
			m.selectedID = ""
			return m, nil
		}
		if !m.cliLaunch {
			switch key {
			case "a":
				m.watchID, m.selectedID, m.doneID, m.doneName = "", "", "", ""
				m.pendingWatch = false
				m.doneSince = time.Time{}
				return m, nil
			case "left":
				return m.cycleFocus(-1), nil
			case "right":
				return m.cycleFocus(1), nil
			}
		}
		if key == "e" {
			if t := m.target(); t != nil {
				m.previousMode = m.mode
				m.mode = adjustMode
				m.adjustID, m.adjustName, m.input = t.ID, t.Name, ""
			}
			return m, nil
		}
		if key == "s" {
			if t := m.target(); t != nil && (t.Status == "running" || t.Status == "paused") {
				if !t.Local && !m.serverOnline() {
					m.setMessage(tr("Server offline – Aktion nicht gesendet", "Server offline – action not sent"))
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
			m.previousMode = m.mode
			m.mode = newMode
			m.input, m.draft = "", ""
			m.history, m.historyIndex = m.startHistory(), -1
			return m, nil
		}
		if key == "r" && !m.cliLaunch {
			// Repeats from the shared server in connected mode; from the
			// process-local completion state in standalone TUI mode.
			if !m.localOnly && !m.serverOnline() {
				m.setMessage(tr("Server offline – Wiederholen nicht gesendet", "Server offline – repeat not sent"))
				return m, nil
			}
			return m, repeatCmd(m.locals, m.localOnly)
		}
		if m.cliLaunch {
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
				m.setMessage(tr("Keine Serverfavoriten im lokalen Modus", "No server favorites in local mode"))
				return m, nil
			}
			favorite, err := favoriteBySelector(m.snap.Templates, "#"+shortcut)
			if err != nil {
				m.setMessage(ErrorText(err))
				return m, nil
			}
			return m.favorite(*favorite, stay)
		}
		if m.mode == watchMode && m.dashboardTimer() != nil {
			return m, nil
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

		case "enter", "alt+enter":
			if m.section == favoritesSection {
				if favorite := m.selectedFavorite(); favorite != nil {
					return m.favorite(*favorite, key == "alt+enter")
				}
			} else if t := m.target(); t != nil {
				m = m.newWatch(t.ID)
				if key == "alt+enter" {
					m.mode = overviewMode
				}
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
	if _, bg, ok := strings.Cut(os.Getenv("COLORFGBG"), ";"); ok {
		fields := strings.Split(bg, ";")
		if n, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
			m.lightBackground = n >= 7 && n != 8
		}
	}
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
