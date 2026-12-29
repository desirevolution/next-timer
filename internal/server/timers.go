package server

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

type Timer struct {
	ID         string
	Name       string
	Duration   time.Duration
	Deadline   time.Time
	Remaining  time.Duration
	Status     string
	CreatedAt  time.Time
	FinishedAt time.Time
	Sound      bool
	Notify     bool
	Alarm      *protocol.BrowserAlarm
}

type TimerOptions struct {
	Sound  bool
	Notify bool
	Alarm  *protocol.BrowserAlarm
}

func enabled(flag *bool) bool { return flag == nil || *flag }

func validateBrowserAlarm(a *protocol.BrowserAlarm) error {
	if a == nil {
		return nil
	}
	if a.Volume != nil && (math.IsNaN(*a.Volume) || math.IsInf(*a.Volume, 0) || *a.Volume < 0 || *a.Volume > 1) {
		return errors.New("Ungültige Lautstärke (0–1)")
	}
	switch a.Tone {
	case "none", "gong", "bell", "digital", "alert":
	default:
		return errors.New("Ungültiger Alarmton")
	}
	switch a.Repeat {
	case "once", "three", "until_ack":
	default:
		return errors.New("Ungültige Alarmwiederholung")
	}
	return nil
}

func parseDuration(input string) (time.Duration, error) {
	input = strings.TrimSpace(input)
	d, err := time.ParseDuration(input)
	if err != nil || d < time.Second || d > 7*24*time.Hour {
		return 0, errors.New("Dauer muss zwischen 1s und 168h liegen (z.B. 10m, 1h30m)")
	}
	return d, nil
}

func (t *Timer) view(now time.Time) TimerView {
	remain := t.Remaining
	if t.Status == "running" {
		remain = t.Deadline.Sub(now)
	}
	if remain < 0 {
		remain = 0
	}
	v := TimerView{ID: t.ID, Name: t.Name, DurationMS: t.Duration.Milliseconds(), RemainingMS: remain.Milliseconds(), Status: t.Status, CreatedAtMS: t.CreatedAt.UnixMilli()}
	if t.Status == "running" {
		v.DeadlineMS = t.Deadline.UnixMilli()
	}
	v.Sound, v.Notify, v.Alarm = t.Sound, t.Notify, t.Alarm
	if !t.FinishedAt.IsZero() {
		v.FinishedAtMS = t.FinishedAt.UnixMilli()
	}
	return v
}

func (s *Service) focusLocked() *Timer {
	var current *Timer
	for _, t := range s.timers {
		if t.Status != "running" {
			continue
		}
		if current == nil || t.Deadline.Before(current.Deadline) || (t.Deadline.Equal(current.Deadline) && (t.CreatedAt.Before(current.CreatedAt) || (t.CreatedAt.Equal(current.CreatedAt) && t.ID < current.ID))) {
			current = t
		}
	}
	return current
}

func (s *Service) Start(name string, duration time.Duration) *TimerView {
	return s.StartConfigured(name, duration, TimerOptions{Sound: true, Notify: true})
}
func (s *Service) StartConfigured(name string, duration time.Duration, options TimerOptions) *TimerView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startConfiguredLocked(name, duration, options, time.Now())
}
func (s *Service) startConfiguredLocked(name string, duration time.Duration, options TimerOptions, now time.Time) *TimerView {
	if strings.TrimSpace(name) == "" {
		name = "Timer"
	}
	timerID := id("t")
	for s.timers[timerID] != nil {
		timerID = id("t")
	}
	t := &Timer{ID: timerID, Name: strings.TrimSpace(name), Duration: duration, Deadline: now.Add(duration), Remaining: duration, Status: "running", CreatedAt: now, Sound: options.Sound, Notify: options.Notify, Alarm: options.Alarm}
	s.timers[t.ID] = t
	s.addRecentLocked(RecentTimer{Name: t.Name, Duration: duration.String(), Sound: options.Sound, Notify: options.Notify, Alarm: options.Alarm, StartedAtMS: now.UnixMilli()})
	s.publishLocked("started", t, now)
	v := t.view(now)
	return &v
}
func (s *Service) StartTemplate(templateID string) (*TimerView, error) {
	s.mu.Lock()
	var selected *Template
	matches := 0
	// IDs always win; names are only accepted when they identify a single favorite.
	for i := range s.templates {
		t := &s.templates[i]
		if t.ID == templateID {
			copy := *t
			selected = &copy
			matches = 1
			break
		}
	}
	if selected == nil {
		for i := range s.templates {
			t := &s.templates[i]
			if strings.EqualFold(t.Name, templateID) {
				copy := *t
				selected = &copy
				matches++
			}
		}
	}
	s.mu.Unlock()
	if matches > 1 {
		return nil, errors.New("Favoritenname ist mehrdeutig; bitte Favoriten-ID verwenden")
	}
	if selected == nil {
		return nil, errors.New("Vorlage nicht gefunden")
	}
	if selected.BrowserOnly {
		return nil, errors.New("Dieser Favorit läuft nur im Browser und kann nicht über den Server oder die CLI gestartet werden")
	}
	d, _ := parseDuration(selected.Duration)
	return s.StartConfigured(selected.Name, d, TimerOptions{Sound: enabled(selected.Sound), Notify: enabled(selected.Notify), Alarm: selected.Alarm}), nil
}
func (s *Service) Control(timerID, action string, delta time.Duration) (*TimerView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	t := s.timers[timerID]
	if t == nil {
		return nil, errors.New("Timer nicht gefunden")
	}
	// The deadline is authoritative: a timer cannot be paused after it expired.
	if t.Status == "running" && !t.Deadline.After(now) {
		s.finishLocked(t, now)
	}
	switch action {
	case "pause":
		if t.Status != "running" {
			return nil, errors.New("Timer läuft nicht")
		}
		t.Remaining = t.Deadline.Sub(now)
		t.Status = "paused"
	case "resume":
		if t.Status != "paused" {
			return nil, errors.New("Timer ist nicht pausiert")
		}
		t.Deadline = now.Add(t.Remaining)
		t.Status = "running"
	case "adjust":
		if t.Status != "running" && t.Status != "paused" {
			return nil, errors.New("Timer ist bereits abgelaufen")
		}
		remain := t.Remaining
		if t.Status == "running" {
			remain = t.Deadline.Sub(now)
		}
		if remain+delta <= 0 {
			s.finishLocked(t, now)
			v := t.view(now)
			return &v, nil
		}
		if remain+delta > 7*24*time.Hour {
			return nil, errors.New("Maximale Restzeit: 168h")
		}
		if t.Duration+delta > 7*24*time.Hour || t.Duration+delta < time.Second {
			return nil, errors.New("Dauer muss zwischen 1s und 168h liegen.")
		}
		t.Remaining = remain + delta
		// Preserve elapsed time while adjusting the total duration.
		// The progress fraction must remain correct even if remaining > original duration.
		t.Duration += delta
		if t.Status == "running" {
			t.Deadline = now.Add(t.Remaining)
		}
	case "stop":
		return s.stopLocked(t, now), nil
	default:
		return nil, errors.New("Ungültige Aktion")
	}
	eventName := map[string]string{"pause": "paused", "resume": "resumed", "adjust": "adjusted"}[action]
	s.publishLocked(eventName, t, now)
	v := t.view(now)
	return &v, nil
}
func (s *Service) finishLocked(t *Timer, now time.Time) {
	if t.Status == "finished" {
		return
	}
	// Use the true deadline even when Tick observes expiration late.
	ended := now
	if t.Status == "running" && t.Deadline.Before(now) {
		ended = t.Deadline
	}
	t.Status = "finished"
	t.Remaining = 0
	t.FinishedAt = now
	s.recordCompletionLocked(t, ended)
	s.publishLocked("finished", t, now)
}

func (s *Service) expireDueLocked(now time.Time) {
	for _, t := range s.timers {
		if t.Status == "running" && !t.Deadline.After(now) {
			s.finishLocked(t, now)
		}
	}

}
func (s *Service) Tick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expireDueLocked(now)
	removed := false
	for id, t := range s.timers {
		if t.Status == "finished" && now.Sub(t.FinishedAt) >= s.finishedTTL {
			delete(s.timers, id)
			removed = true
		}
	}
	if removed {
		s.publishLocked("cleanup", nil, now)
	}
}
