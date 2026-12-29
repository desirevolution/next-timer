package client

import (
	"github.com/desirevolution/next-timer/internal/protocol"
	"sort"
	"strings"
	"time"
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

// Compare deadlines instead of clamped remaining times. Multiple overdue
// running timers still retain their actual expiry order.
func timerBefore(a, b protocol.TimerView, skew time.Duration) bool {
	stamp := func(t protocol.TimerView, value int64) int64 {
		if !t.Local {
			return value - skew.Milliseconds()
		}
		return value
	}
	if a.Status != b.Status {
		return a.Status == "running"
	}
	if a.Status == "running" {
		x, y := stamp(a, a.DeadlineMS), stamp(b, b.DeadlineMS)
		if x != y {
			return x < y
		}
	}
	x, y := stamp(a, a.CreatedAtMS), stamp(b, b.CreatedAtMS)
	if x != y {
		return x < y
	}
	return a.ID < b.ID
}

func (m tuiModel) orderedTimers() []protocol.TimerView {
	list := activeTimers(m.snap)
	sort.SliceStable(list, func(i, j int) bool { return timerBefore(list[i], list[j], m.skew) })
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
	var best *protocol.TimerView
	for i := range m.snap.Timers {
		t := &m.snap.Timers[i]
		if t.Status != "running" && t.Status != "paused" {
			continue
		}
		if best == nil || timerBefore(*t, *best, m.skew) {
			best = t
		}
	}
	return best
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
