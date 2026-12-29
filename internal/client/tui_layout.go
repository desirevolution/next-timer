package client

import (
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/desirevolution/next-timer/internal/protocol"
)

// One palette, one cell-aware layout. The application never paints the terminal
// background; foreground contrast follows its reported background.
type tuiPalette struct{ title, muted, running, amber, red, cyan, selected, rule lipgloss.Style }

func palette(m tuiModel) tuiPalette {
	base := lipgloss.NewStyle()
	p := tuiPalette{title: base.Bold(true), muted: base, running: base.Bold(true), amber: base.Bold(true), red: base.Bold(true), cyan: base.Bold(true), selected: base.Bold(true), rule: base}
	if _, off := os.LookupEnv("NO_COLOR"); off {
		return p
	}
	tone := lipgloss.LightDark(!m.lightBackground)
	p.muted = p.muted.Foreground(tone(lipgloss.Color("#52606D"), lipgloss.Color("#A5B0BF")))
	p.running = p.running.Foreground(tone(lipgloss.Color("#146A4B"), lipgloss.Color("#75D5AC")))
	p.amber = p.amber.Foreground(tone(lipgloss.Color("#805000"), lipgloss.Color("#F2BC65")))
	p.red = p.red.Foreground(tone(lipgloss.Color("#B31636"), lipgloss.Color("#FF5766")))
	p.cyan = p.cyan.Foreground(tone(lipgloss.Color("#006B7A"), lipgloss.Color("#77DDEC")))
	p.selected = p.selected.Background(tone(lipgloss.Color("#D5E6E4"), lipgloss.Color("#29434A")))
	p.rule = p.rule.Foreground(tone(lipgloss.Color("#A9B2BA"), lipgloss.Color("#455363")))
	return p
}
func viewSize(m tuiModel) (int, int) {
	w, h := m.width, m.height
	if w < 1 {
		w = 80
	}
	if h < 1 {
		h = 30
	}
	return w, h
}
func clipLine(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}
func shortName(s string, w int) string { return clipLine(strings.TrimSpace(cleanWatchName(s)), w) }
func padLine(s string, w int) string {
	s = clipLine(s, w)
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
func centerLine(s string, w int) string {
	s = clipLine(s, w)
	return strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
}
func fitFrame(lines []string, w, h int) string {
	if len(lines) > h {
		lines = lines[:h]
	}
	for i := range lines {
		lines[i] = clipLine(lines[i], w)
	}
	return strings.Join(lines, "\n")
}
func ruleLine(p tuiPalette, w int) string { return p.rule.Render(strings.Repeat("─", max(0, w))) }

type keyHint struct{ key, de, en string }

func (k keyHint) label() string { return k.key + " " + tr(k.de, k.en) }

var (
	hintHelp     = keyHint{"?", "Hilfe", "Help"}
	hintQuit     = keyHint{"q", "Ende", "Quit"}
	hintNew      = keyHint{"n", "Neu", "New"}
	hintTab      = keyHint{"Tab", "Bereich", "Panel"}
	hintSelect   = keyHint{"↑↓/j/k", "Auswahl", "Select"}
	hintEnter    = keyHint{"Enter", "Öffnen/Start", "Open/start"}
	hintPause    = keyHint{"p", "Pause/Weiter", "Pause/resume"}
	hintRepeat   = keyHint{"r", "Wiederholen", "Repeat"}
	hintStop     = keyHint{"s", "Stopp", "Stop"}
	hintWatch    = keyHint{"f", "Vollbild", "Full screen"}
	hintEdit     = keyHint{"e", "Zeit ändern", "Adjust time"}
	hintAuto     = keyHint{"a", "Auto", "Auto"}
	hintCycle    = keyHint{"←→", "Fokus", "Focus"}
	hintAdjust   = keyHint{"+/−", "1 Min.", "1 min"}
	hintBack     = keyHint{"Esc", "Zurück", "Back"}
	hintShortcut = keyHint{"1–9/0", "Start", "Start"}
)

func hintsLine(width int, hints ...keyHint) string {
	// Keep the first (most important) hints whole rather than cut an action label.
	var parts []string
	used := 0
	for _, hint := range hints {
		label := hint.label()
		n := ansi.StringWidth(label)
		if len(parts) > 0 {
			n += 3
		}
		if used+n <= width {
			parts = append(parts, label)
			used += n
		}
	}
	return strings.Join(parts, " · ")
}
func footerLine(m tuiModel, p tuiPalette, w int) string {
	if m.cliLaunch {
		return p.muted.Render(hintsLine(w, hintQuit, hintHelp, hintWatch, hintPause, hintStop, hintEdit, hintAdjust))
	}
	keys := []keyHint{hintHelp, hintQuit, hintTab, hintSelect, hintEnter, hintNew, hintWatch, hintPause, hintStop, hintEdit, hintAuto, hintCycle, hintRepeat, hintAdjust, hintShortcut}
	if m.section == favoritesSection {
		keys = []keyHint{hintHelp, hintQuit, hintTab, hintSelect, keyHint{"Enter", "Start", "Start"}, hintNew, hintShortcut, hintWatch, hintPause, hintStop, hintEdit, hintAuto, hintCycle, hintRepeat, hintAdjust}
	}
	if m.mode == watchMode {
		keys = []keyHint{hintBack, hintQuit, hintHelp, hintWatch, hintPause, hintStop, hintEdit, hintAdjust}
		keys = append(keys, hintAuto, hintCycle, hintNew, hintRepeat)
	}
	return p.muted.Render(hintsLine(w, keys...))
}
func connectionStyle(m tuiModel, p tuiPalette) lipgloss.Style {
	if m.localOnly {
		return p.cyan
	}
	if m.connection != connLive {
		return p.amber
	}
	return p.running
}
func editorLine(p tuiPalette, input string, w int) string {
	input = cleanWatchName(input)
	avail := max(1, w-3)
	if n := ansi.StringWidth(input); n > avail {
		input = ansi.TruncateLeft(input, n-avail+1, "…")
	}
	return p.running.Render("› ") + input + "▌"
}
func renderTUI(m tuiModel) string {
	w, h := viewSize(m)
	p := palette(m)
	switch m.mode {
	case helpMode:
		return renderHelp(m, p, w, h)
	case newMode:
		inner := dialogInner(w)
		lines := []string{editorLine(p, m.input, inner)}
		q, local, err := m.startPreview()
		if err != nil {
			lines = append(lines, p.red.Render(ErrorText(err)))
		} else {
			origin := tr("Server", "Server")
			if local {
				origin = tr("lokal", "local")
			}
			lines = append(lines, p.title.Render(shortName(q.Name, inner)), p.running.Render(formatClock(q.Duration)+" · "+origin))
		}
		if m.message != "" {
			lines = append(lines, p.red.Render(shortName(m.message, inner)))
		}
		lines = append(lines, p.muted.Render(tr("10m Kaffee · !5m · #1 · ↑↓ Verlauf", "10m Coffee · !5m · #1 · ↑↓ History")), connectionStyle(m, p).Render(m.connectionLabel()))

		footer := tr("Enter Start · Alt+Enter Übersicht · Esc Abbruch", "Enter Start · Alt+Enter Overview · Esc Cancel")
		if dialogInner(w) < ansi.StringWidth(footer) {
			footer = "Enter Start · Alt+Enter · Esc"
		}
		return renderDialog(p, w, h, tr("NEUER TIMER", "NEW TIMER"), lines, footer)
	case adjustMode:
		old, next, _, err := m.adjustmentPreview()
		lines := []string{p.title.Render(shortName(m.adjustName, max(1, w-6))), editorLine(p, m.input, dialogInner(w))}
		if err != nil {
			lines = append(lines, p.red.Render(ErrorText(err)))
		} else {
			lines = append(lines, p.running.Render(formatClock(old)+" → "+formatClock(next)))
			if next == 0 {
				lines = append(lines, p.red.Render(tr("Timer wird beendet", "Timer will finish")))
			}
		}
		if m.message != "" {
			lines = append(lines, p.red.Render(shortName(m.message, dialogInner(w))))
		}
		lines = append(lines, p.muted.Render(tr("+30s oder -2m", " +30s or -2m")))
		return renderDialog(p, w, h, tr("ZEIT ÄNDERN", "ADJUST TIME"), lines, tr("Enter Anwenden · Esc Abbruch", "Enter Apply · Esc Cancel"))
	case confirmStopMode:
		return renderDialog(p, w, h, tr("TIMER STOPPEN?", "STOP TIMER?"), []string{p.red.Render(shortName(m.confirmName, max(1, w-6))), p.muted.Render(fmt.Sprintf(tr("Timer #%s wirklich beenden?", "Really stop timer #%s?"), cleanWatchName(m.confirmID)))}, tr("Enter Ja · Esc Nein", "Enter Yes · Esc No"))
	case watchMode:
		return renderFocus(m, p, w, h)
	default:
		return renderOverview(m, p, w, h)
	}
}
func dialogWidth(w int) int { return min(72, max(1, w-2)) }
func dialogInner(w int) int {
	if w < 8 {
		return max(1, w)
	}
	return max(1, dialogWidth(w)-4)
}
func renderDialog(p tuiPalette, w, h int, title string, lines []string, footer string) string {
	if w < 8 || h < 8 {
		content := append([]string{title}, lines...)
		if len(content) >= h {
			content = content[:max(1, h-1)]
		}
		return fitFrame(append(content, footer), w, h)
	}
	outer := dialogWidth(w)
	inner := dialogInner(w)
	// The border consumes two cells horizontally and vertically. No fixed
	// minimum body height or implicit wrapping can enlarge the frame.
	content := []string{p.title.Render(clipLine(title, inner))}
	for _, line := range lines {
		content = append(content, clipLine(line, inner))
	}
	if len(content) > h-3 {
		content = content[:max(1, h-3)]
	}
	content = append(content, p.muted.Render(clipLine(footer, inner)))
	var boxed []string
	boxed = append(boxed, p.rule.Render("╭"+strings.Repeat("─", outer-2)+"╮"))
	for _, line := range content {
		boxed = append(boxed, p.rule.Render("│")+" "+padLine(line, inner)+" "+p.rule.Render("│"))
	}
	boxed = append(boxed, p.rule.Render("╰"+strings.Repeat("─", outer-2)+"╯"))
	var out []string
	for i := 0; i < (h-len(boxed))/2; i++ {
		out = append(out, "")
	}
	for _, line := range boxed {
		out = append(out, centerLine(line, w))
	}
	return fitFrame(out, w, h)
}
func helpLines(w int) []string {
	raw := []string{
		"n  " + tr("Neuer Timer: 10m Kaffee", "New timer: 10m Coffee"),
		"!5m  " + tr("Lokaler Timer (in Eingabe)", "Local timer (in input)"),
		"Alt+Enter  " + tr("Start in Übersicht", "Start in overview"),
		"Alt+1–9/0  " + tr("Favorit in Übersicht", "Favorite in overview"),
		hintShortcut.label() + " — " + tr("nur zugewiesene Favoriten", "assigned favorites only"),
		hintTab.label(), hintSelect.label(), hintEnter.label(), hintWatch.label(), hintAuto.label(), hintCycle.label(),
		"Space / " + hintPause.label(), hintAdjust.label(), hintEdit.label(),
		hintStop.label(),
		hintRepeat.label(), hintBack.label(),
		"⌁  " + tr("Lokaler Timer / Favorit", "Local timer / favorite"),
		"q / Ctrl+C  " + tr("Client beenden (lokale Timer enden)", "Quit client (local timers end)"),
	}
	var lines []string
	for _, line := range raw {
		lines = append(lines, strings.Split(ansi.Wrap(line, dialogInner(w), ""), "\n")...)
	}
	return lines
}
func helpPageSize(m tuiModel) int {
	w, h := viewSize(m)
	if w < 8 || h < 8 {
		return max(1, h-2)
	}
	return max(1, h-4)
}
func helpMaxOffset(m tuiModel) int {
	w, _ := viewSize(m)
	return max(0, len(helpLines(w))-helpPageSize(m))
}
func renderHelp(m tuiModel, p tuiPalette, w, h int) string {
	lines := helpLines(w)
	page := helpPageSize(m)
	start := min(max(0, m.helpOffset), helpMaxOffset(m))
	end := min(len(lines), start+page)
	title := tr("TASTENHILFE", "KEYBOARD HELP")
	if len(lines) > page {
		title += fmt.Sprintf(" %d–%d/%d", start+1, end, len(lines))
	}
	return renderDialog(p, w, h, title, lines[start:end], tr("↑↓ Scrollen · Esc Zurück", "↑↓ Scroll · Esc Back"))
}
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
func timerStyle(m tuiModel, p tuiPalette, t protocol.TimerView) lipgloss.Style {
	if m.awaitingConfirmation(t) || t.Status == "paused" {
		return p.amber
	}
	if t.Status == "finished" || m.remaining(t) <= 10*time.Second {
		return p.red
	}
	if t.Local {
		return p.cyan
	}
	return p.running
}
func timerStatus(m tuiModel, t protocol.TimerView) string {
	if m.awaitingConfirmation(t) {
		return tr("Bestätigung ausstehend", "Confirmation pending")
	}
	if t.Status == "paused" {
		return tr("Ⅱ Pausiert", "Ⅱ Paused")
	}
	if t.Status == "finished" {
		return tr("Fertig", "Finished")
	}
	return tr("● Läuft", "● Running")
}
func progress(m tuiModel, p tuiPalette, t protocol.TimerView, w int) string {
	w = max(0, w)
	f := 0.
	if t.DurationMS > 0 {
		f = 1 - float64(m.remaining(t).Milliseconds())/float64(t.DurationMS)
	}
	n := int(float64(w)*max(0., min(1., f)) + .5)
	return timerStyle(m, p, t).Render(strings.Repeat("━", n)) + p.rule.Render(strings.Repeat("─", w-n))
}

// Shared countdown for both dashboard and fullscreen, with its row budget
// calculated before choosing the glyph size. No separate compact renderer.
func countdownLines(m tuiModel, p tuiPalette, t protocol.TimerView, w, h int, focus bool) []string {
	if h <= 0 || w <= 0 {
		return nil
	}
	clock := formatClock(m.remaining(t))
	style := timerStyle(m, p, t)
	name := shortName(t.Name, w)
	local := ""
	if t.Local {
		local = tr(" · lokal", " · local")
	}
	focusLabel := "Auto"
	if m.watchID != "" {
		focusLabel = tr("Fixiert", "Pinned")
	}
	status := timerStatus(m, t) + local + " · " + focusLabel
	if h == 1 {
		return []string{style.Render(clipLine(clock+" "+status+" "+name, w))}
	}
	if h == 2 {
		return []string{p.title.Render(clipLine(name, w)), style.Render(clipLine(clock+" "+status, w))}
	}
	if h == 3 {
		return []string{p.title.Render(name), style.Render(clipLine(clock+" "+status, w)), progress(m, p, t, w)}
	}
	hint := " (" + shortDurationLabel(t.DurationMS) + local + ")"
	if ansi.StringWidth(hint)+3 <= w {
		name = shortName(t.Name, w-ansi.StringWidth(hint)) + hint
	}
	header := p.title.Render(clipLine(name, w))
	headingText := strings.ToUpper(timerStatus(m, t))
	if m.awaitingConfirmation(t) {
		headingText = timerStatus(m, t)
	}
	heading := style.Render(clipLine(headingText+local+" · "+focusLabel, w))
	if !focus {
		heading = style.Render(clipLine(status, w))
	}
	// Name, status, progress and optional elapsed/total details are reserved.
	details := h >= 6
	reserved := 3
	if details {
		reserved++
	}
	lines := []string{header, heading}
	big := largeClockAdaptive(clock, w, max(1, h-reserved))
	glyphs := strings.Split(big, "\n")
	if len(glyphs) > h-reserved {
		glyphs = []string{clock}
	}
	spare := max(0, h-reserved-len(glyphs))
	for i := 0; i < spare/2; i++ {
		lines = append(lines, "")
	}
	for _, line := range glyphs {
		lines = append(lines, padLine(centerLine(style.Render(line), w), w))
	}
	for i := 0; i < spare-spare/2; i++ {
		lines = append(lines, "")
	}
	lines = append(lines, progress(m, p, t, w))
	if details {
		elapsed := max(time.Duration(0), time.Duration(t.DurationMS)*time.Millisecond-m.remaining(t))
		lines = append(lines, p.muted.Render(clipLine(formatClock(elapsed)+tr(" vergangen · Gesamt ", " elapsed · Total ")+formatClock(time.Duration(t.DurationMS)*time.Millisecond), w)))
	}
	return lines
}
func idleLines(m tuiModel, p tuiPalette, w, h int) []string {
	if h <= 0 {
		return nil
	}
	lines := []string{p.title.Render(tr("Kein aktiver Timer", "No active timer")), p.muted.Render(hintNew.label())}
	if m.snap.LastFinished != nil {
		lines = append(lines, p.running.Render(clipLine("r · "+cleanWatchName(m.snap.LastFinished.Name)+" "+m.snap.LastFinished.Duration, w)))
	}
	if f := m.selectedFavorite(); f != nil && !m.cliLaunch && m.section == favoritesSection {
		if len(lines) < h {
			lines = append(lines, p.title.Render(shortName(f.Name, w)))
		}
		if len(lines) < h {
			if d, e := parseDuration(f.Duration); e == nil {
				size := max(1, h-len(lines)-1)
				for _, line := range strings.Split(largeClockAdaptive(formatClock(d), w, size), "\n") {
					lines = append(lines, centerLine(p.cyan.Render(line), w))
				}
			}
		}
		if len(lines) < h {
			lines = append(lines, p.muted.Render(tr("Enter · Favorit starten", "Enter · Start favorite")))
		}
	}
	return lines[:min(h, len(lines))]
}
func renderFocus(m tuiModel, p tuiPalette, w, h int) string {
	if h < 2 {
		if t := m.dashboardTimer(); t != nil {
			return fitFrame(countdownLines(m, p, *t, w, h, true), w, h)
		}
		return fitFrame([]string{footerLine(m, p, w)}, w, h)
	}
	top := connectionStyle(m, p).Render(m.connectionLabel())
	footer := footerLine(m, p, w)
	budget := h - 2
	var message string
	if m.message != "" && budget > 1 {
		message = p.red.Render(shortName(m.message, w))
		budget--
	}
	var body []string
	if !m.doneSince.IsZero() && !m.cliLaunch {
		body = []string{p.title.Render(shortName(m.doneName, w)), p.red.Render(tr("F E R T I G", "D O N E")), p.muted.Render(tr("Nächster Timer wird übernommen …", "Switching to next timer …"))}
	} else if t := m.dashboardTimer(); t != nil {
		body = countdownLines(m, p, *t, w, budget, true)
	} else if m.pendingWatch {
		body = []string{p.muted.Render(tr("Timer wird geladen …", "Loading timer …"))}
	} else {
		body = idleLines(m, p, w, budget)
	}
	if len(body) > budget {
		body = body[:budget]
	}
	result := []string{top}
	for _, line := range body {
		result = append(result, centerLine(line, w))
	}
	for len(result) < h-1 && len(result) < budget+1 {
		result = append(result, "")
	}
	if message != "" {
		result = append(result, message)
	}
	result = append(result, footer)
	return fitFrame(result, w, h)
}
func listTitle(p tuiPalette, heading string, count int, active bool) string {
	marker := ""
	style := p.title
	if active {
		marker = "● "
		style = p.running
	}
	return style.Render(marker+heading) + p.muted.Render(fmt.Sprintf(" %d", count))
}
func alignedRow(left, right string, w int) string {
	right = clipLine(right, max(0, w))
	lw := max(0, w-ansi.StringWidth(right)-1)
	if lw == 0 {
		return right
	}
	return padLine(left, lw) + " " + right
}
func favoriteRows(m tuiModel, p tuiPalette, w, h int) []string {
	if h <= 0 {
		return nil
	}
	favorites := m.favorites()
	lines := []string{clipLine(listTitle(p, tr("FAVORITEN", "FAVORITES"), len(favorites), m.section == favoritesSection && !m.cliLaunch), w)}
	if h == 1 {
		return lines
	}
	if len(favorites) == 0 {
		return append(lines, p.muted.Render(tr("Keine Favoriten", "No favorites")))
	}
	var rows []string
	selected := -1
	var group string
	selectedGroup := ""
	groupRow := 0
	selectedGroupRow := -1
	for i, t := range favorites {
		if i == 0 || !strings.EqualFold(group, t.Group) {
			group = t.Group
			label := group
			if label == "" {
				label = tr("Ohne Gruppe", "Ungrouped")
			}
			groupRow = len(rows)
			rows = append(rows, p.muted.Render(shortName(label, w)))
		}
		marker := "  "
		if m.section == favoritesSection && !m.cliLaunch && i == m.favoriteIndex {
			marker = "› "
			selected = len(rows)
			selectedGroup = group
			selectedGroupRow = groupRow
		}
		shortcut := t.Shortcut
		if shortcut == "" {
			shortcut = "·"
		}
		right := t.Duration
		if t.BrowserOnly {
			right += " ⌁"
		}
		row := alignedRow(marker+shortcut+" "+cleanWatchName(t.Name), right, w)
		if selected == len(rows) {
			row = p.selected.Render(row)
		}
		rows = append(rows, row)
	}
	capacity := h - 1
	start := 0
	if selected >= capacity {
		start = selected - capacity + 1
	}
	// Keep the selected row even if a group heading does not fit.
	start = min(start, max(0, len(rows)-capacity))
	if len(rows) > capacity && w >= 16 {
		if selectedGroupRow >= 0 && selectedGroupRow < start {
			if selectedGroup == "" {
				selectedGroup = tr("Ohne Gruppe", "Ungrouped")
			}
			lines[0] += " · " + cleanWatchName(selectedGroup)
		}
		lines[0] = alignedRow(lines[0], fmt.Sprintf("%d/%d", min(max(m.favoriteIndex+1, 1), len(favorites)), len(favorites)), w)
	}
	return append(lines, rows[start:min(len(rows), start+capacity)]...)
}
func timerRows(m tuiModel, p tuiPalette, w, h int) []string {
	if h <= 0 {
		return nil
	}
	timers := m.otherTimers()
	lines := []string{clipLine(listTitle(p, tr("WEITERE TIMER", "OTHER TIMERS"), len(timers), m.section == timersSection && !m.cliLaunch), w)}
	if h == 1 {
		return lines
	}
	if len(timers) == 0 {
		return append(lines, p.muted.Render(tr("Keine weiteren Timer", "No other timers")))
	}
	rowHeight := 1
	if h >= 1+2*len(timers) && w >= 26 {
		rowHeight = 2
	}
	capacity := max(1, (h-1)/rowHeight)
	start := 0
	if m.section == timersSection {
		for i, t := range timers {
			if t.ID == m.selectedID && i >= capacity {
				start = i - capacity + 1
			}
		}
	}
	for _, t := range timers[start:min(len(timers), start+capacity)] {
		marker := "  "
		selected := m.section == timersSection && !m.cliLaunch && t.ID == m.selectedID
		if selected {
			marker = "› "
		}
		symbol := ""
		if t.Status == "paused" {
			symbol = "Ⅱ "
		}
		if m.awaitingConfirmation(t) {
			symbol = "? "
		}
		if t.Local {
			symbol += "⌁ "
		}
		label := marker + symbol + cleanWatchName(t.Name)
		if t.Local {
			suffix := tr(" · lokal", " · local")
			if ansi.StringWidth(label+suffix)+9 <= w {
				label += suffix
			}
		}
		if w >= 46 {
			id := " [" + displayTimerID(m.snap, t.ID) + "]"
			if ansi.StringWidth(label+id)+10 <= w {
				label += id
			}
		}
		row := alignedRow(label, timerStyle(m, p, t).Render(formatClock(m.remaining(t))), w)
		if selected {
			row = p.selected.Render(row)
		}
		lines = append(lines, row)
		if rowHeight == 2 {
			lines = append(lines, "  "+progress(m, p, t, max(0, w-2)))
		}
	}
	return lines
}
func favoriteWanted(m tuiModel) int {
	list := m.favorites()
	n := 1 + len(list)
	if len(list) == 0 {
		return 2
	}
	for i, t := range list {
		if i == 0 || !strings.EqualFold(t.Group, list[i-1].Group) {
			n++
		}
	}
	return n
}

// Partition remaining rows between the two lists. A short screen keeps one
// selectable row in the active list, then gives spare space to the other.
func listBudgets(m tuiModel, h int) (timers, favorites int) {
	if h <= 0 {
		return 0, 0
	}
	if h == 1 {
		if m.section == timersSection {
			return 1, 0
		}
		return 0, 1
	}
	if h < 4 {
		if m.section == timersSection {
			return 2, h - 2
		}
		return h - 2, 2
	}
	tw := max(2, 1+2*len(m.otherTimers()))
	fw := favoriteWanted(m)
	timers = min(tw, max(2, h/2))
	favorites = h - timers
	if favorites > fw {
		n := min(favorites-fw, max(0, tw-timers))
		timers += n
		favorites -= n
	}
	if timers > tw {
		favorites += timers - tw
		timers = tw
	}
	return
}
func renderOverview(m tuiModel, p tuiPalette, w, h int) string {
	brand := "nexttimer"
	if w >= 50 {
		brand = "◴ " + brand
	}
	header := p.title.Render(brand) + "  " + connectionStyle(m, p).Render(m.connectionLabel())
	if w < 30 {
		header = connectionStyle(m, p).Render(m.connectionLabel())
	}
	if w >= 72 {
		header = alignedRow(header, p.muted.Render(fmt.Sprintf(tr("%d Timer aktiv", "%d active timers"), len(m.orderedTimers()))), w)
	}
	if h <= 1 {
		if t := m.dashboardTimer(); t != nil {
			return fitFrame(countdownLines(m, p, *t, w, h, false), w, h)
		}
		return fitFrame([]string{header}, w, h)
	}
	budget := h - 2
	message := ""
	if m.message != "" && budget > 1 {
		message = p.red.Render(shortName(m.message, w))
		budget--
	}
	body := []string{}
	main := m.dashboardTimer()
	renderMain := func(w, h int) []string {
		if !m.doneSince.IsZero() {
			lines := []string{p.title.Render(shortName(m.doneName, w)), p.red.Render(tr("F E R T I G", "D O N E"))}
			return lines[:min(h, len(lines))]
		}
		if m.pendingWatch {
			if h <= 0 {
				return nil
			}
			return []string{p.muted.Render(tr("Timer wird geladen …", "Loading timer …"))}
		}
		if main == nil {
			return idleLines(m, p, w, h)
		}
		lines := countdownLines(m, p, *main, w, h, false)
		if m.section == timersSection && (m.selectedID == "" || m.selectedID == main.ID) && len(lines) > 0 {
			lines[0] = p.selected.Render(clipLine("› "+lines[0], w))
		}
		return lines
	}
	if w >= 72 && budget >= 8 {
		// ~60% left, remaining width right; vertical separator occupies 3 cells.
		leftW := (w - 3) * 60 / 100
		rightW := w - 3 - leftW
		left := renderMain(leftW, budget)
		th, fh := listBudgets(m, budget-1)
		right := timerRows(m, p, rightW, th)
		for len(right) < th {
			right = append(right, "")
		}
		right = append(right, ruleLine(p, rightW))
		right = append(right, favoriteRows(m, p, rightW, fh)...)
		for i := 0; i < budget; i++ {
			a, b := "", ""
			if i < len(left) {
				a = left[i]
			}
			if i < len(right) {
				b = right[i]
			}
			body = append(body, padLine(a, leftW)+" "+p.rule.Render("│")+" "+clipLine(b, rightW))
		}
	} else {
		mainH := min(max(0, budget-4), max(3, budget/3))
		if mainH == 0 && budget > 0 && (main != nil || m.pendingWatch || !m.doneSince.IsZero()) {
			mainH = 1
		}
		body = append(body, renderMain(w, mainH)...)
		if len(body) > mainH {
			body = body[:mainH]
		}
		th, fh := listBudgets(m, budget-len(body))
		body = append(body, timerRows(m, p, w, th)...)
		body = append(body, favoriteRows(m, p, w, fh)...)
	}
	result := append([]string{header}, body...)
	for len(result) < budget+1 {
		result = append(result, "")
	}
	if message != "" {
		result = append(result, message)
	}
	result = append(result, footerLine(m, p, w))
	return fitFrame(result, w, h)
}
