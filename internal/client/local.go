package client

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

// localStore is deliberately process-local. Closing the client ends its timers;
// no network request, AWTRIX update or server-side alarm is generated.
type localStore struct {
	mu           sync.Mutex
	next         int
	timers       []localEntry
	lastFinished *protocol.CompletedTimer
}

type localEntry struct {
	timer    protocol.TimerView
	deadline time.Time
}

func isLocalID(id string) bool { return strings.HasPrefix(id, "L") && len(id) > 1 }

func (s *localStore) create(duration time.Duration, name string) protocol.TimerView {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	if strings.TrimSpace(name) == "" {
		name = "Timer"
	}
	now := time.Now()
	t := protocol.TimerView{
		ID: "L" + strconv.Itoa(s.next), Name: name, Status: "running",
		DurationMS: duration.Milliseconds(), RemainingMS: duration.Milliseconds(),
		CreatedAtMS: now.UnixMilli(), DeadlineMS: now.Add(duration).UnixMilli(), Local: true,
	}
	s.timers = append(s.timers, localEntry{timer: t, deadline: now.Add(duration)})
	return t
}

// recordFinishedLocked is only called when holding the local store lock.
func (s *localStore) recordFinishedLocked(t protocol.TimerView, end time.Time) {
	if s.lastFinished != nil && end.UnixMilli() < s.lastFinished.EndedAtMS {
		return
	}
	s.lastFinished = &protocol.CompletedTimer{Name: t.Name, Duration: (time.Duration(t.DurationMS) * time.Millisecond).String(), BrowserOnly: true, Sound: t.Sound, Notify: t.Notify, Alarm: t.Alarm, EndedAtMS: end.UnixMilli()}
}
func (s *localStore) completed() *protocol.CompletedTimer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastFinished == nil {
		return nil
	}
	item := *s.lastFinished
	return &item
}

const localFinishedTTL = 30 * time.Second

func (s *localStore) snapshot() []protocol.TimerView { return s.snapshotAt(time.Now()) }

func (s *localStore) snapshotAt(now time.Time) []protocol.TimerView {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Retain the completion long enough to be observed without accumulating
	// every expired timer for the entire terminal session.
	s.timers = slices.DeleteFunc(s.timers, func(e localEntry) bool {
		return e.timer.Status == "finished" && now.Sub(time.UnixMilli(e.timer.FinishedAtMS)) >= localFinishedTTL
	})
	out := make([]protocol.TimerView, 0, len(s.timers))
	for i := range s.timers {
		entry := &s.timers[i]
		if entry.timer.Status == "running" {
			left := entry.deadline.Sub(now)
			if left <= 0 {
				entry.timer.Status = "finished"
				entry.timer.RemainingMS = 0
				entry.timer.FinishedAtMS = now.UnixMilli()
				s.recordFinishedLocked(entry.timer, entry.deadline)
			} else {
				entry.timer.RemainingMS = left.Milliseconds()
				entry.timer.DeadlineMS = entry.deadline.UnixMilli()
			}
		}
		out = append(out, entry.timer)
	}
	return out
}

func (s *localStore) control(id, action, delta string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i := range s.timers {
		e := &s.timers[i]
		if e.timer.ID != id {
			continue
		}
		if e.timer.Status == "running" && !e.deadline.After(now) {
			e.timer.Status = "finished"
			e.timer.RemainingMS = 0
			e.timer.FinishedAtMS = now.UnixMilli()
			s.recordFinishedLocked(e.timer, e.deadline)
		}
		switch action {
		case "pause":
			if e.timer.Status != "running" {
				return fmt.Errorf("%s", tr("Timer läuft nicht", "Timer is not running"))
			}
			e.timer.RemainingMS = e.deadline.Sub(now).Milliseconds()
			e.timer.Status = "paused"
		case "resume":
			if e.timer.Status != "paused" {
				return fmt.Errorf("%s", tr("Timer ist nicht pausiert", "Timer is not paused"))
			}
			e.deadline = now.Add(time.Duration(e.timer.RemainingMS) * time.Millisecond)
			e.timer.DeadlineMS = e.deadline.UnixMilli()
			e.timer.Status = "running"
		case "adjust":
			if e.timer.Status != "running" && e.timer.Status != "paused" {
				return fmt.Errorf("%s", tr("Timer ist bereits beendet", "Timer has already finished"))
			}
			d, err := time.ParseDuration(delta)
			if err != nil || (d > -time.Second && d < time.Second) || d > 168*time.Hour || d < -168*time.Hour {
				return fmt.Errorf("%s", tr("Zeitänderung muss zwischen 1s und 168h liegen", "Time adjustment must be between 1s and 168h"))
			}
			rem := time.Duration(e.timer.RemainingMS) * time.Millisecond
			if e.timer.Status == "running" {
				rem = e.deadline.Sub(now)
			}
			newRemaining := rem + d
			if newRemaining <= 0 {
				e.timer.Status = "finished"
				e.timer.FinishedAtMS = now.UnixMilli()
				s.recordFinishedLocked(e.timer, now)
				e.timer.RemainingMS = 0
				return nil
			}
			total := e.timer.DurationMS + d.Milliseconds()
			if newRemaining > 168*time.Hour || total > (168*time.Hour).Milliseconds() || total < time.Second.Milliseconds() {
				return fmt.Errorf("%s", tr("Dauer muss zwischen 1s und 168h liegen", "Duration must be between 1s and 168h"))
			}
			e.timer.DurationMS = total
			e.timer.RemainingMS = newRemaining.Milliseconds()
			if e.timer.Status == "running" {
				e.deadline = now.Add(newRemaining)
				e.timer.DeadlineMS = e.deadline.UnixMilli()
			}
		case "stop":
			if e.timer.Status == "running" || e.timer.Status == "paused" {
				s.recordFinishedLocked(e.timer, now)
			}
			s.timers = append(s.timers[:i], s.timers[i+1:]...)
		default:
			return fmt.Errorf(tr("unbekannte Aktion: %s", "Unknown action: %s"), action)
		}
		return nil
	}
	return fmt.Errorf(tr("lokaler Timer %s nicht gefunden", "Local timer %s not found"), id)
}

// timerNow is the clock in the timer's own time domain. Only server
// deadlines and creation timestamps are affected by server clock skew.
func timerNow(t protocol.TimerView, now time.Time, skew time.Duration) time.Time {
	if t.Local {
		return now
	}
	return now.Add(skew)
}

// mergeLocal selects the shortest remaining running timer on a common time
// basis. It never mutates the server snapshot or server's focus.
func mergeLocal(remote protocol.Snapshot, local []protocol.TimerView, skew time.Duration) protocol.Snapshot {
	remote.Timers = append(append([]protocol.TimerView(nil), remote.Timers...), local...)
	var best *protocol.TimerView
	for i := range remote.Timers {
		t := &remote.Timers[i]
		if t.Status != "running" {
			continue
		}
		if best == nil {
			best = t
			continue
		}
		if timerBefore(*t, *best, skew) {
			best = t
		}
	}
	remote.FocusID = ""
	if best != nil {
		remote.FocusID = best.ID
	}
	return remote
}
