package server

import (
	"errors"
	"log"
	"reflect"
	"time"
)

// Persist at most five distinct recent server timer configurations.
// Ignore timestamp for deduplication and move repeated configurations to front.
func (s *Service) addRecentLocked(item RecentTimer) {
	list := []RecentTimer{item}
	for _, old := range s.recent {
		if old.Name == item.Name && old.Duration == item.Duration && old.Sound == item.Sound &&
			old.Notify == item.Notify && reflect.DeepEqual(old.Alarm, item.Alarm) {
			continue
		}
		list = append(list, old)
		if len(list) == 5 {
			break
		}
	}
	s.recent = list
	if err := writeJSONAtomic(s.templatePath+".recent.json", list); err != nil {
		log.Printf("Verlauf nicht speicherbar: %v", err)
	}
}

// recordCompletionLocked compares the actual end instant, not the order in
// which a delayed tick or request happened to notice the end.
func (s *Service) recordCompletionLocked(t *Timer, ended time.Time) {
	if s.lastFinished != nil && ended.UnixMilli() < s.lastFinished.EndedAtMS {
		return
	}
	item := &CompletedTimer{Name: t.Name, Duration: t.Duration.String(), Sound: t.Sound, Notify: t.Notify, Alarm: t.Alarm, EndedAtMS: ended.UnixMilli()}
	s.lastFinished = item

	if err := writeJSONAtomic(s.templatePath+".last-finished.json", item); err != nil {
		log.Printf("Letzter Timer nicht speicherbar: %v", err)
	}
}

// RepeatLast atomically reads the most recent server-wide completion and
// starts a new timer with the same configuration. A repeat does not change
// the last-completed record until the new timer actually ends.
func (s *Service) RepeatLast() (*TimerView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expireDueLocked(now)
	if s.lastFinished == nil {
		return nil, errors.New("Noch kein beendeter Timer vorhanden")
	}
	item := *s.lastFinished
	duration, err := parseDuration(item.Duration)
	if err != nil {
		return nil, err
	}
	return s.startConfiguredLocked(item.Name, duration, TimerOptions{Sound: item.Sound, Notify: item.Notify, Alarm: item.Alarm}, now), nil
}

func (s *Service) ClearRecent() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := writeJSONAtomic(s.templatePath+".recent.json", []RecentTimer{}); err != nil {
		return err
	}
	s.recent = []RecentTimer{}
	s.publishLocked("history", nil, time.Now())
	return nil
}
