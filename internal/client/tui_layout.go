package client

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/desirevolution/next-timer/internal/protocol"
)

// Only presentation lives in this file. Networking, timer selection and
// key handling stay in tui_bubbletea.go.
var (
	titleStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#E6EDF5")).Bold(true)
	mutedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8795A7"))
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#75D5AC")).Bold(true)
	warningStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5766")).Bold(true)
	borderStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#394555"))
	panelStyle    = lipgloss.NewStyle().Background(lipgloss.Color("#1B2734"))
	selectedStyle = lipgloss.NewStyle().Background(lipgloss.Color("#284B50")).Foreground(lipgloss.Color("#FFFFFF"))
)

func viewSize(m tuiModel) (int, int) {
	width, height := m.width, m.height
	if width < 1 {
		width = 80
	}
	if height < 1 {
		height = 30
	}
	return width, height
}

func renderTUI(m tuiModel) string {
	width, height := viewSize(m)
	switch m.mode {
	case helpMode:
		return renderDialog(width, height, tr("TASTENHILFE", "KEYBOARD HELP"), []string{
			tr("n                 Neuer Timer: 10m Kaffee (Server)", "n                 New timer: 10m Coffee (server)"),
			tr("n, !5m Kaffee     Lokalen Client-Timer starten", "n, !5m Coffee     Start a local client timer"),
			tr("Alt+Enter         Starten und Übersicht behalten", "Alt+Enter         Start and stay in overview"),
			tr("Alt+1–9 / Alt+0   Favorit starten, Übersicht behalten", "Alt+1–9 / Alt+0   Start favorite, stay in overview"),
			tr("1–9 / 0           Zugewiesenen Favoriten starten + Fokus", "1–9 / 0           Start assigned favorite + focus"),
			tr("Tab               Bereich wechseln", "Tab               Switch panel"),
			tr("↑/↓ oder j/k      Eintrag auswählen", "↑/↓ or j/k        Select item"),
			tr("Enter             Starten / Ansehen", "Enter             Start / view"),
			tr("r                 Zuletzt beendeten Timer wiederholen", "r                 Repeat last completed timer"),
			tr("Space / p         Pause / Fortsetzen", "Space / p         Pause / resume"),
			tr("+ / −             Eine Minute ändern", "+ / −             Adjust by one minute"),
			tr("x                 Stoppen (nur in der Übersicht)", "x                 Stop (overview only)"),
			tr("Esc               Zurück / Auswahl aufheben", "Esc               Back / clear selection"),
			tr("q / Ctrl+C        Client schließen (lokale Timer enden dabei)", "q / Ctrl+C        Quit client (local timers end)"),
			"",
			tr("Esc · Zurück", "Esc · Back"),
		})
	case newMode:
		return renderDialog(width, height, tr("NEUER TIMER", "NEW TIMER"), []string{
			mutedStyle.Render(tr("Dauer und optional Name", "Duration and optional name")),
			"",
			accentStyle.Render("› ") + m.input + "▌",
			"",
			mutedStyle.Render(tr("Beispiel: 10m Kaffee oder !5m Kaffee (lokal)", "Example: 10m Coffee or !5m Coffee (local)")),
			mutedStyle.Render(m.connectionLabel()),
			tr("Enter · Fokus     Alt+Enter · Übersicht     Esc · Abbrechen", "Enter · Focus     Alt+Enter · Overview     Esc · Cancel"),
		})
	case confirmStopMode:
		return renderDialog(width, height, tr("TIMER STOPPEN?", "STOP TIMER?"), []string{
			warningStyle.Render(shortName(m.confirmName, max(12, width-15))),
			mutedStyle.Render(fmt.Sprintf(tr("Timer #%s wirklich beenden?", "Really stop timer #%s?"), m.confirmID)),
			"",
			tr("Enter · Bestätigen     Esc · Abbrechen", "Enter · Confirm     Esc · Cancel"),
		})
	case watchMode:
		return renderFocus(m, width, height)
	default:
		return renderOverview(m, width, height)
	}
}

func renderDialog(width, height int, heading string, lines []string) string {
	content := titleStyle.Render(heading) + "\n\n" + strings.Join(lines, "\n")
	innerWidth := min(max(24, width-6), 58)
	if width < 36 {
		innerWidth = max(12, width-6)
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#49576B")).
		Padding(1, 2).
		Width(innerWidth).
		Render(content)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func styledProgress(fraction float64, width int, urgent bool) string {
	width = max(6, width)
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	n := int(float64(width)*fraction + .5)
	c := accentStyle
	if urgent {
		c = warningStyle
	}
	return c.Render(strings.Repeat("━", n)) + mutedStyle.Render(strings.Repeat("─", width-n))
}

// shortDurationLabel is a compact hint about the timer's configured duration.
// The hint is presentation-only: it does not change timer execution.
func shortDurationLabel(ms int64) string {
	sec := ms / 1000
	if sec < 60 {
		return fmt.Sprintf(tr("%d Sek.", "%d sec."), sec)
	}
	if sec < 3600 {
		if sec%60 == 0 {
			return fmt.Sprintf(tr("%d Min.", "%d min."), sec/60)
		}
		return fmt.Sprintf(tr("%d:%02d Min.", "%d:%02d min."), sec/60, sec%60)
	}
	if sec%3600 == 0 {
		return fmt.Sprintf(tr("%d Std.", "%d hrs."), sec/3600)
	}
	if sec%60 == 0 {
		return fmt.Sprintf(tr("%d Std. %d Min.", "%d hrs. %d min."), sec/3600, sec%3600/60)
	}
	return formatClock(time.Duration(ms) * time.Millisecond)
}

func renderFocus(m tuiModel, width, height int) string {
	footerText := tr("Space Pause · +/− 1 Min. · Esc Übersicht · q Ende", "Space Pause · +/− 1 min · Esc Overview · q Quit")
	if m.cliLaunch {
		footerText = tr("Space Pause · +/− 1 Min. · Esc/q Ende", "Space Pause · +/− 1 min · Esc/q Quit")
	}
	if width < 59 {
		footerText = tr("Space Pause · Esc Zurück · q Ende", "Space Pause · Esc Back · q Quit")
		if m.cliLaunch {
			footerText = tr("Space Pause · Esc/q Ende", "Space Pause · Esc/q Quit")
		}
	}
	if !m.localOnly && m.connection != connLive {
		footerText = m.connectionLabel() + " · " + footerText
	}
	if m.message != "" {
		footerText = m.connectionLabel() + " · " + m.message
	}
	footer := lipgloss.PlaceHorizontal(width, lipgloss.Center, mutedStyle.Render(shortName(footerText, max(1, width))))

	var body string
	if !m.doneSince.IsZero() && !m.cliLaunch {
		body = lipgloss.JoinVertical(lipgloss.Center,
			mutedStyle.Render(shortName(m.doneName, width-6)),
			"",
			warningStyle.Render(tr("F E R T I G", "D O N E")),
			"",
			mutedStyle.Render(tr("Nächster Timer wird übernommen …", "Switching to next timer …")),
		)
	} else if t := findTimer(m.snap, m.watchID); t != nil && (t.Status == "running" || t.Status == "paused") {
		rem := m.remaining(*t)
		urgent := t.Status == "running" && rem <= 10*time.Second
		clockStyle := titleStyle
		if urgent {
			clockStyle = warningStyle
		}
		name := t.Name
		hint := shortDurationLabel(t.DurationMS)
		if t.Local {
			hint += tr(" · lokal", " · local")
		}
		suffix := " (" + hint + ")"
		// Keep the duration muted, without sacrificing space for the clock.
		maxName := max(6, width-6-lipgloss.Width(suffix))
		label := titleStyle.Render(shortName(name, maxName)) + mutedStyle.Render(suffix)
		status := accentStyle.Render(strings.ToUpper(timerStatus(m, *t)))
		if m.awaitingConfirmation(*t) {
			status = warningStyle.Render(tr("Bestätigung ausstehend", "Confirmation pending"))
		}
		if t.Status == "paused" {
			status = mutedStyle.Render(tr("Ⅱ PAUSIERT", "Ⅱ PAUSED"))
		}
		digits := largeClockAdaptive(formatClock(rem), width-4, max(5, height-10))
		if lipgloss.Width(digits) > width-2 {
			digits = formatClock(rem)
		}
		fraction := 0.0
		if t.DurationMS > 0 {
			fraction = 1 - float64(rem.Milliseconds())/float64(t.DurationMS)
		}
		progress := styledProgress(fraction, min(72, max(6, width-8)), urgent)
		body = lipgloss.JoinVertical(lipgloss.Center,
			label,
			status,
			"",
			clockStyle.Render(digits),
			"",
			progress,
		)
	} else {
		body = mutedStyle.Render(tr("Timer wird geladen …", "Loading timer …"))
	}
	return lipgloss.Place(width, max(1, height-1), lipgloss.Center, lipgloss.Center, body) + "\n" + footer
}

// Keep timer rows compact after switching to longer opaque server IDs.
// The selected timer and all control requests still use its full ID.
func displayTimerID(s protocol.Snapshot, id string) string {
	for length := 6; length < len(id); length++ {
		prefix := id[:length]
		if timer, err := mainTimer(s, prefix, false); err == nil && timer.ID == id {
			return prefix
		}
	}
	return id
}

func connectionStyle(m tuiModel) string {
	style := accentStyle
	if !m.localOnly && !m.serverOnline() {
		style = warningStyle
	}
	return style.Render(m.connectionLabel())
}

func timerStatus(m tuiModel, t protocol.TimerView) string {
	if m.awaitingConfirmation(t) {
		return tr("Bestätigung ausstehend", "Confirmation pending")
	}
	if t.Status == "paused" {
		return tr("Ⅱ Pausiert", "Ⅱ Paused")
	}
	return tr("● Läuft", "● Running")
}

func renderOverviewCompact(m tuiModel, width, height int) string {
	usable := max(18, width-2)
	var sections []string
	head := titleStyle.Render("nexttimer") + mutedStyle.Render("  ·  ") + connectionStyle(m)
	sections = append(sections, head, borderStyle.Render(strings.Repeat("─", min(usable, 90))))
	focus := findTimer(m.snap, m.snap.FocusID)
	if focus == nil {
		sections = append(sections, mutedStyle.Render(tr("KEIN LAUFENDER TIMER", "NO RUNNING TIMER")),
			titleStyle.Render(tr("Bereit für deinen nächsten Countdown", "Ready for your next countdown")))
		if m.snap.LastFinished != nil {
			sections = append(sections, accentStyle.Render(fmt.Sprintf(tr("↻ R · %s wiederholen", "↻ R · Repeat %s"), shortName(m.snap.LastFinished.Name, max(10, width-26)))))
		}
	} else {
		rem := m.remaining(*focus)
		urgent := focus.Status == "running" && rem <= 10*time.Second
		s := titleStyle
		if urgent {
			s = warningStyle
		}
		fraction := 0.0
		if focus.DurationMS > 0 {
			fraction = 1 - float64(rem.Milliseconds())/float64(focus.DurationMS)
		}
		clock := s.Render(formatClock(rem))
		label := mutedStyle.Render(tr("AKTUELL  ·  ", "CURRENT  ·  ")) + titleStyle.Render(shortName(focus.Name, max(10, width-20)))
		sections = append(sections, label,
			lipgloss.JoinHorizontal(lipgloss.Center, clock, "  "+accentStyle.Render(timerStatus(m, *focus))),
			styledProgress(fraction, min(60, usable), urgent))
	}
	sections = append(sections, "", titleStyle.Render(tr("FAVORITEN", "FAVORITES"))+tabIndicator(m.section == favoritesSection))
	cols := 1
	if width >= 74 {
		cols = 2
	}
	favRows := max(1, min(5, (height-15)/3))
	pageSize := max(cols, cols*favRows)
	start := 0
	if m.section == favoritesSection && len(m.snap.Templates) > pageSize {
		start = (m.favoriteIndex / pageSize) * pageSize
	}
	if len(m.snap.Templates) == 0 {
		sections = append(sections, mutedStyle.Render(tr("Keine Favoriten · im Web bearbeiten", "No favorites · edit in web app")))
	} else {
		cellWidth := max(12, (usable-cols+1)/cols-2)
		for i := start; i < len(m.snap.Templates) && i < start+pageSize; i += cols {
			var cells []string
			for j := 0; j < cols; j++ {
				if i+j >= len(m.snap.Templates) {
					break
				}
				t := m.snap.Templates[i+j]
				hotkey := t.Shortcut
				if hotkey == "" {
					hotkey = "·"
				}
				label := shortName(t.Name, max(4, cellWidth-14))
				if t.BrowserOnly {
					label += " ⌁"
				}
				line := fmt.Sprintf("%s  %s  ·  %s", hotkey, label, t.Duration)
				st := panelStyle.Padding(0, 1).Width(cellWidth)
				if m.section == favoritesSection && i+j == m.favoriteIndex {
					st = selectedStyle.Padding(0, 1).Width(cellWidth)
				}
				cells = append(cells, st.Render(line))
			}
			sections = append(sections, lipgloss.JoinHorizontal(lipgloss.Top, cells...))
		}
		if len(m.snap.Templates) > pageSize {
			sections = append(sections, mutedStyle.Render(fmt.Sprintf(tr("  %d–%d von %d Favoriten", "  %d–%d of %d favorites"), start+1, min(start+pageSize, len(m.snap.Templates)), len(m.snap.Templates))))
		}
	}
	sections = append(sections, "", titleStyle.Render(tr("WEITERE TIMER", "OTHER TIMERS"))+tabIndicator(m.section == timersSection))
	other := make([]protocol.TimerView, 0)
	for _, t := range activeTimers(m.snap) {
		if t.ID != m.snap.FocusID {
			other = append(other, t)
		}
	}
	if len(other) == 0 {
		sections = append(sections, mutedStyle.Render(tr("Keine weiteren Timer", "No other timers")))
	}
	maxRows := max(1, min(5, height-len(sections)-3))
	offset := 0
	if m.section == timersSection && m.selectedID != "" {
		for i, t := range other {
			if t.ID == m.selectedID && i >= maxRows {
				offset = i - maxRows + 1
			}
		}
	}
	for i := offset; i < len(other) && i < offset+maxRows; i++ {
		t := other[i]
		selected := m.section == timersSection && m.selectedID == t.ID
		prefix := "  "
		if selected {
			prefix = "› "
		}
		stateLabel := formatClock(m.remaining(t))
		if t.Status == "paused" {
			stateLabel += tr(" · pausiert", " · paused")
		} else if m.awaitingConfirmation(t) {
			stateLabel += tr(" · offen", " · pending")
		}
		name := t.Name
		if t.Local {
			name += tr(" (lokal)", " (local)")
		}
		id := displayTimerID(m.snap, t.ID)
		row := fmt.Sprintf("%s%s  %s  %s", prefix, id, shortName(name, max(1, usable-len(prefix)-len(id)-lipgloss.Width(stateLabel)-4)), stateLabel)
		if selected {
			row = selectedStyle.Render(row)
		} else {
			row = mutedStyle.Render(row)
		}
		sections = append(sections, row)
	}
	footer := mutedStyle.Render(tr("1–9/0 Start · r Wiederholen · n Neu · Tab Bereich · ↑↓ Auswahl · Enter · ? Hilfe · q Ende", "1–9/0 Start · r Repeat · n New · Tab Panel · ↑↓ Select · Enter · ? Help · q Quit"))
	if width < 72 {
		footer = mutedStyle.Render(tr("1–9/0 Start · r Wiederholen · n Neu · Tab Wechsel · ? Hilfe · q Ende", "1–9/0 Start · r Repeat · n New · Tab Switch · ? Help · q Quit"))
	}
	// Keep footer visible on short terminals. Prioritize the timer and favorites.
	if len(sections)+1 > height {
		sections = sections[:max(0, height-1)]
	}
	if m.message != "" {
		footer = warningStyle.Render(shortName(m.message, max(1, width-3)))
	}
	sections = append(sections, footer)
	return strings.Join(sections, "\n")
}

func tabIndicator(active bool) string {
	if active {
		return accentStyle.Render(tr("  • ausgewählt", "  • selected"))
	}
	return ""
}

// renderOverviewPanels uses stable Lazygit-inspired panes: favorites and timers
// on the left, an always-visible live detail pane on the right.
func renderOverviewPanels(m tuiModel, width, height int) string {
	const gap = 1
	leftW := min(43, max(28, width*35/100))
	rightW := width - leftW - gap
	if rightW < 36 {
		return renderOverviewCompact(m, width, height)
	}
	bodyH := max(12, height-3)
	favH := max(8, bodyH*54/100)
	timerH := bodyH - favH
	if timerH < 6 {
		timerH = 6
		favH = bodyH - timerH
	}
	left := lipgloss.JoinVertical(lipgloss.Left,
		panelBox(favoritesPanelLines(m, leftW-4, favH-2), leftW, favH, m.section == favoritesSection),
		panelBox(timersPanelLines(m, leftW-4, timerH-2), leftW, timerH, m.section == timersSection),
	)
	right := panelBox(detailPanelLines(m, rightW-4, bodyH-2), rightW, bodyH, false)
	host := shortName(serverURL, max(12, width-42))
	if m.localOnly {
		host = tr("ohne Server / AWTRIX", "without server / AWTRIX")
	}
	header := titleStyle.Render(" nexttimer ") + mutedStyle.Render("  │  ") + connectionStyle(m) + mutedStyle.Render("    "+host)
	footer := mutedStyle.Render(tr(" Tab Panel  │  j/k Auswahl  │  1–9/0 Start  │  Enter Öffnen  │  r Wiederholen  │  n Neu  │  Space Pause  │  x Stop  │  ? Hilfe  │  q Beenden", " Tab Panel  │  j/k Select  │  1–9/0 Start  │  Enter Open  │  r Repeat  │  n New  │  Space Pause  │  x Stop  │  ? Help  │  q Quit"))
	if width < 112 {
		footer = mutedStyle.Render(tr(" Tab Wechsel  ·  j/k Auswahl  ·  1–9/0 Start  ·  Enter  ·  r Wiederholen  ·  n Neu  ·  ? Hilfe  ·  q Ende", " Tab Switch  ·  j/k Select  ·  1–9/0 Start  ·  Enter  ·  r Repeat  ·  n New  ·  ? Help  ·  q Quit"))
	}
	if m.message != "" {
		footer = warningStyle.Render(shortName(m.message, width-4))
	}
	return lipgloss.PlaceHorizontal(width, lipgloss.Left, header) + "\n" +
		lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", gap), right) + "\n" +
		lipgloss.PlaceHorizontal(width, lipgloss.Left, footer)
}

func panelBox(lines []string, width, height int, active bool) string {
	innerW := max(8, width-4)
	innerH := max(1, height-2)
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	for i, line := range lines {
		if lipgloss.Width(line) > innerW {
			lines[i] = shortName(line, innerW)
		}
	}
	border := lipgloss.Color("#435267")
	if active {
		border = lipgloss.Color("#72DEB3")
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Padding(0, 1).Width(innerW).Render(strings.Join(lines, "\n"))
}

func favoritesPanelLines(m tuiModel, innerW, innerH int) []string {
	count := len(m.snap.Templates)
	heading := titleStyle.Render(tr("FAVORITEN", "FAVORITES")) + mutedStyle.Render(fmt.Sprintf("  (%d)", count))
	if m.section == favoritesSection {
		heading += accentStyle.Render("  ●")
	}
	lines := []string{heading, mutedStyle.Render(strings.Repeat("─", max(1, innerW-1)))}
	if count == 0 {
		return append(lines, "", mutedStyle.Render(tr("Keine Favoriten", "No favorites")), mutedStyle.Render(tr("Im Browser hinzufügen", "Add in browser")))
	}
	maxRows := max(1, innerH-4)
	start := 0
	if m.section == favoritesSection && m.favoriteIndex >= maxRows {
		start = m.favoriteIndex - maxRows + 1
	}
	for i := start; i < count && i < start+maxRows; i++ {
		t := m.snap.Templates[i]
		num := t.Shortcut
		if num == "" {
			num = " "
		}
		name := t.Name
		maxName := max(5, innerW-len(t.Duration)-9)
		name = shortName(name, maxName)
		line := fmt.Sprintf(" %s  %-*s %s", num, maxName, name, t.Duration)
		if t.BrowserOnly {
			line = fmt.Sprintf(" %s  %s  %s", num, shortName(name, max(5, innerW-len(t.Duration)-12)), t.Duration) + "  ⌁"
		}
		if m.section == favoritesSection && i == m.favoriteIndex {
			line = selectedStyle.Width(innerW).Render("›" + strings.TrimPrefix(line, " "))
		}
		lines = append(lines, line)
	}
	if count > maxRows {
		lines = append(lines, mutedStyle.Render(fmt.Sprintf(tr("  %d–%d von %d", "  %d–%d of %d"), start+1, min(count, start+maxRows), count)))
	}
	return lines
}

func timersPanelLines(m tuiModel, innerW, innerH int) []string {
	active := activeTimers(m.snap)
	heading := titleStyle.Render(tr("WEITERE TIMER", "OTHER TIMERS")) + mutedStyle.Render(fmt.Sprintf("  (%d)", len(active)))
	if m.section == timersSection {
		heading += accentStyle.Render("  ●")
	}
	lines := []string{heading, mutedStyle.Render(strings.Repeat("─", max(1, innerW-1)))}
	if len(active) == 0 {
		return append(lines, "", mutedStyle.Render(tr("Keine laufenden Timer", "No running timers")))
	}
	maxRows := max(1, innerH-4)
	start := 0
	if m.section == timersSection && m.selectedID != "" {
		for i, t := range active {
			if t.ID == m.selectedID && i >= maxRows {
				start = i - maxRows + 1
			}
		}
	}
	for i := start; i < len(active) && i < start+maxRows; i++ {
		t := active[i]
		clock := formatClock(m.remaining(t))
		if t.Status == "paused" {
			clock = "Ⅱ " + clock
		} else if m.awaitingConfirmation(t) {
			clock += " ?"
		}
		marker := " "
		if t.ID == m.snap.FocusID {
			marker = "◆"
		}
		id := displayTimerID(m.snap, t.ID)
		nameWidth := max(1, innerW-lipgloss.Width(clock)-len(id)-5)
		n := shortName(t.Name, nameWidth)
		line := fmt.Sprintf(" %s %s %s%s %s", marker, id, n, strings.Repeat(" ", max(0, nameWidth-lipgloss.Width(n))), clock)
		if m.section == timersSection && t.ID == m.selectedID {
			line = selectedStyle.Width(innerW).Render("›" + strings.TrimPrefix(line, " "))
		}
		lines = append(lines, line)
	}
	if len(active) > maxRows {
		lines = append(lines, mutedStyle.Render(fmt.Sprintf(tr("  %d–%d von %d", "  %d–%d of %d"), start+1, min(len(active), start+maxRows), len(active))))
	}
	return lines
}

func detailPanelLines(m tuiModel, innerW, innerH int) []string {
	head := []string{titleStyle.Render("COUNTDOWN") + mutedStyle.Render("  /  DETAILS"), mutedStyle.Render(strings.Repeat("─", max(1, innerW-1)))}
	var t *protocol.TimerView
	if m.section == timersSection && m.selectedID != "" {
		t = findTimer(m.snap, m.selectedID)
	}
	if t == nil {
		t = findTimer(m.snap, m.snap.FocusID)
	}
	if t == nil {
		head = append(head, "", mutedStyle.Render(tr("Kein laufender Timer", "No running timer")), "", accentStyle.Render(tr("Neuen Timer starten: n", "Start a new timer: n")), mutedStyle.Render(tr("Favorit starten: 1–9/0 / Enter", "Start favorite: 1–9/0 / Enter")))
		if m.snap.LastFinished != nil {
			head = append(head, "", mutedStyle.Render(tr("ZULETZT BEENDET", "LAST COMPLETED")), titleStyle.Render(shortName(m.snap.LastFinished.Name, innerW-2)), accentStyle.Render(tr("r · Wiederholen (", "r · Repeat (")+m.snap.LastFinished.Duration+")"))
		}
		if len(m.snap.Templates) > 0 && m.section == favoritesSection {
			fav := m.snap.Templates[min(m.favoriteIndex, len(m.snap.Templates)-1)]
			head = append(head, "", mutedStyle.Render(tr("AUSGEWÄHLTER FAVORIT", "SELECTED FAVORITE")), titleStyle.Render(shortName(fav.Name, innerW-2)), accentStyle.Render(tr("Dauer: ", "Duration: ")+fav.Duration))
		}
		return head
	}
	rem := m.remaining(*t)
	urgent := t.Status == "running" && rem <= 10*time.Second
	st := accentStyle
	if urgent {
		st = warningStyle
	}
	status := tr("● LÄUFT", "● RUNNING")
	if t.Status == "paused" {
		status = tr("Ⅱ PAUSIERT", "Ⅱ PAUSED")
		st = mutedStyle
	}
	if urgent {
		status = tr("● LETZTE 10 SEKUNDEN", "● LAST 10 SECONDS")
	}
	if m.awaitingConfirmation(*t) {
		status = tr("Bestätigung ausstehend", "Confirmation pending")
		st = warningStyle
	}
	label := t.Name
	if t.Local {
		label += tr(" · LOKAL", " · LOCAL")
	}
	head = append(head, "", titleStyle.Render(shortName(label, innerW-2)), st.Render(status), "")
	clock := formatClock(rem)
	big := largeClockAdaptive(clock, innerW-3, min(9, max(5, innerH-14)))
	if lipgloss.Width(big) > innerW {
		big = clock
	}
	for _, line := range strings.Split(st.Render(big), "\n") {
		head = append(head, lipgloss.PlaceHorizontal(innerW, lipgloss.Center, line))
	}
	frac := 0.0
	if t.DurationMS > 0 {
		frac = 1 - float64(rem.Milliseconds())/float64(t.DurationMS)
	}
	head = append(head, "", styledProgress(frac, max(6, min(innerW-2, 60)), urgent), "")
	head = append(head, mutedStyle.Render("ID #"+t.ID+tr("   │   Gesamt ", "   │   Total ")+formatClock(time.Duration(t.DurationMS)*time.Millisecond)))
	head = append(head, "", mutedStyle.Render(tr("Space Pause/Weiter   +/− 1 Min", "Space Pause/resume   +/− 1 min")), mutedStyle.Render(tr("Enter / w Vollbild     x Stoppen", "Enter / w Full screen     x Stop")))
	return head
}

func renderOverview(m tuiModel, width, height int) string {
	if width < 72 || height < 19 {
		return renderOverviewCompact(m, width, height)
	}
	return renderOverviewPanels(m, width, height)
}
