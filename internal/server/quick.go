package server

import (
	"errors"
	"github.com/desirevolution/next-timer/internal/protocol"
	"time"
)

// StartQuick resolves shortcut and starts the timer under one service lock.
// A shortcut only ever resolves a server-side favorite.
func (s *Service) StartQuick(input string) (*TimerView, error) {
	parsed, err := protocol.ParseQuickInput(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if parsed.Shortcut != "" {
		for _, favorite := range s.templates {
			if favorite.Shortcut != parsed.Shortcut || favorite.BrowserOnly {
				continue
			}
			duration, err := parseDuration(favorite.Duration)
			if err != nil {
				return nil, protocol.InvalidQuick("INVALID_DURATION", err.Error())
			}
			return s.startConfiguredLocked(favorite.Name, duration,
				TimerOptions{Sound: enabled(favorite.Sound), Notify: enabled(favorite.Notify), Alarm: favorite.Alarm}, time.Now()), nil
		}
		return nil, protocol.InvalidQuick("FAVORITE_NOT_FOUND", "Kein serverseitiger Favorit für #"+parsed.Shortcut+" zugewiesen.")
	}
	return s.startConfiguredLocked(parsed.Name, parsed.Duration, TimerOptions{Sound: true, Notify: true}, time.Now()), nil
}

// StopNext stops the next *running* timer, never a paused or finished one.
// Expirations are processed at this instant before selecting the target;
// both the selection and stop are atomic with respect to other REST actions.
func (s *Service) StopNext() *TimerView {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expireDueLocked(now)
	target := s.focusLocked()
	if target == nil {
		return nil
	}
	return s.stopLocked(target, now)
}

// stopLocked is shared by ID-based and next/stop endpoints.
// Its returned view follows the existing stop endpoint's response semantics.
func (s *Service) stopLocked(timer *Timer, now time.Time) *TimerView {
	if timer.Status == "running" || timer.Status == "paused" {
		s.recordCompletionLocked(timer, now)
	}
	delete(s.timers, timer.ID)
	s.publishLocked("stopped", timer, now)
	view := timer.view(now)
	return &view
}

func quickErrorCode(err error) string {
	var quickErr *protocol.QuickInputError
	if errors.As(err, &quickErr) {
		return quickErr.Code
	}
	return "INVALID_INPUT"
}
