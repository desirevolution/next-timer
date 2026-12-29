package server

import (
	"sort"
	"time"
)

func (s *Service) snapshotLocked(now time.Time) Snapshot {
	out := Snapshot{ServerNowMS: now.UnixMilli(), Timers: make([]TimerView, 0, len(s.timers)), Templates: append([]Template{}, s.templates...), Groups: groupNames(s.templates), Recent: append([]RecentTimer{}, s.recent...), LastFinished: s.lastFinished}
	if f := s.focusLocked(); f != nil {
		out.FocusID = f.ID
	}
	for _, t := range s.timers {
		out.Timers = append(out.Timers, t.view(now))
	}
	rank := func(status string) int {
		switch status {
		case "running":
			return 0
		case "paused":
			return 1
		default:
			return 2
		}
	}
	sort.Slice(out.Timers, func(i, j int) bool {
		a, b := out.Timers[i], out.Timers[j]
		if rank(a.Status) != rank(b.Status) {
			return rank(a.Status) < rank(b.Status)
		}
		if a.Status == "running" && a.DeadlineMS != b.DeadlineMS {
			return a.DeadlineMS < b.DeadlineMS
		}
		return a.CreatedAtMS > b.CreatedAtMS
	})
	// The stored slice is the user-defined order; do not sort by name.
	return out
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked(time.Now())
}

func (s *Service) publishLocked(typ string, t *Timer, now time.Time) {
	if typ == "finished" && t != nil && len(s.finishQueues) > 0 {
		s.enqueueFinishLocked(t.view(now))
	}
	if len(s.subscribers) == 0 {
		return
	}
	ev := Event{Type: typ, State: s.snapshotLocked(now)}
	if t != nil {
		v := t.view(now)
		ev.Timer = &v
	}
	for c := range s.subscribers {
		select {
		case c <- ev:
		default:
			select {
			case <-c:
			default:
			}
			select {
			case c <- ev:
			default:
			}
		}
	}
}
func (s *Service) Subscribe() (chan Event, func()) {
	c := make(chan Event, 32)
	s.mu.Lock()
	s.subscribers[c] = struct{}{}
	c <- Event{Type: "snapshot", State: s.snapshotLocked(time.Now())}
	s.mu.Unlock()
	return c, func() { s.mu.Lock(); delete(s.subscribers, c); close(c); s.mu.Unlock() }
}
