package client

import (
	"github.com/desirevolution/next-timer/internal/protocol"
	"sort"
	"strings"
)

// Keep grouping and navigation in the same order. The API's group order
// wins; older snapshots without Groups retain their GroupOrder values.
func orderedFavorites(s protocol.Snapshot) []protocol.Template {
	list := append([]protocol.Template(nil), s.Templates...)
	ranks := map[string]int{}
	for i, g := range s.Groups {
		ranks[strings.ToLower(g)] = i
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Group == "" {
			return false
		}
		if b.Group == "" {
			return true
		}
		ai, aok := ranks[strings.ToLower(a.Group)]
		bi, bok := ranks[strings.ToLower(b.Group)]
		if aok && bok {
			return ai < bi
		}
		if aok != bok {
			return aok
		}
		if a.GroupOrder != b.GroupOrder {
			return a.GroupOrder < b.GroupOrder
		}
		return strings.ToLower(a.Group) < strings.ToLower(b.Group)
	})
	return list
}
func (m tuiModel) favorites() []protocol.Template { return orderedFavorites(m.snap) }
func (m tuiModel) selectedFavorite() *protocol.Template {
	list := m.favorites()
	if m.favoriteIndex < 0 || m.favoriteIndex >= len(list) {
		return nil
	}
	return &list[m.favoriteIndex]
}
func (m tuiModel) orderedTimers() []protocol.TimerView {
	list := activeTimers(m.snap)
	created := func(t protocol.TimerView) int64 {
		if !t.Local {
			return t.CreatedAtMS - m.skew.Milliseconds()
		}
		return t.CreatedAtMS
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Status != b.Status {
			return a.Status == "running"
		}
		if a.Status == "running" && m.remaining(a) != m.remaining(b) {
			return m.remaining(a) < m.remaining(b)
		}
		if created(a) != created(b) {
			return created(a) < created(b)
		}
		return a.ID < b.ID
	})
	return list
}

// Dashboard-only fallback: the server and compact watch still ignore paused
// timers for automatic selection. The earliest created paused timer is shown
// only when no running timer exists.
func (m tuiModel) dashboardTimer() *protocol.TimerView {
	if !m.doneSince.IsZero() {
		return nil
	}
	if m.watchID != "" {
		t := findTimer(m.snap, m.watchID)
		if t != nil && (t.Status == "running" || t.Status == "paused") {
			return t
		}
		return nil
	}
	list := m.orderedTimers()
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}
func (m tuiModel) otherTimers() []protocol.TimerView {
	list := m.orderedTimers()
	main := m.dashboardTimer()
	if main == nil {
		return list
	}
	for i, t := range list {
		if t.ID == main.ID {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

// A compact display prefix is never used as a control target.
func displayTimerID(s protocol.Snapshot, id string) string {
	for length := 6; length < len(id); length++ {
		prefix := id[:length]
		if timer, err := mainTimer(s, prefix, false); err == nil && timer.ID == id {
			return prefix
		}
	}
	return id
}
