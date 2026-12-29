package server

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

type TimerView = protocol.TimerView
type Template = protocol.Template
type Snapshot = protocol.Snapshot
type RecentTimer = protocol.RecentTimer
type CompletedTimer = protocol.CompletedTimer
type Event = protocol.Event

type Service struct {
	mu           sync.Mutex
	timers       map[string]*Timer
	templates    []Template
	templatePath string
	recent       []RecentTimer
	lastFinished *CompletedTimer
	finishedTTL  time.Duration
	subscribers  map[chan Event]struct{}
	finishQueues map[chan TimerView]struct{}
}

// IDs are opaque and safe in URL paths. A timer uses 80 random bits so
// a surviving client cannot accidentally target a replacement after restart.
func id(prefix string) string {
	var raw [10]byte
	if prefix == "f" {
		return "f-" + randomID(raw[:5])
	}
	return randomID(raw[:])
}

func randomID(raw []byte) string {
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw))
}
func NewService(path string, ttl time.Duration) (*Service, error) {
	s := &Service{timers: make(map[string]*Timer), templatePath: path, finishedTTL: ttl, subscribers: make(map[chan Event]struct{}), templates: []Template{}}
	data, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(data, &s.templates); err != nil {
			return nil, fmt.Errorf("Vorlagen nicht lesbar: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// Keep recent timer history in a separate file so existing templates.json
	// remains backwards-compatible with older installations.
	if recentBytes, readErr := os.ReadFile(path + ".recent.json"); readErr == nil {
		if err := json.Unmarshal(recentBytes, &s.recent); err != nil {
			return nil, fmt.Errorf("Verlauf nicht lesbar: %w", err)
		}
		if len(s.recent) > 5 {
			s.recent = s.recent[:5]
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return nil, readErr
	}
	// Persist completion separately from start history and templates.
	if b, readErr := os.ReadFile(path + ".last-finished.json"); readErr == nil {
		var last CompletedTimer
		if err := json.Unmarshal(b, &last); err != nil {
			return nil, fmt.Errorf("Letzter Timer nicht lesbar: %w", err)
		}
		if _, err := parseDuration(last.Duration); err != nil {
			return nil, fmt.Errorf("Letzter Timer ungültig: %w", err)
		}
		if err := validateBrowserAlarm(last.Alarm); err != nil {
			return nil, err
		}
		if last.EndedAtMS <= 0 {
			return nil, errors.New("Ungültiger Abschlusszeitpunkt")
		}
		s.lastFinished = &last
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return nil, readErr
	}
	groupPositions := map[string]int{}
	maxPosition := 0
	for _, t := range s.templates {
		if t.GroupOrder > maxPosition {
			maxPosition = t.GroupOrder
		}
	}
	for i := range s.templates {
		t := &s.templates[i]
		group, err := cleanGroup(t.Group)
		if err != nil {
			return nil, fmt.Errorf("Vorlage %s: %w", t.Name, err)
		}
		t.Group = group
		if group != "" {
			key := strings.ToLower(group)
			if position, ok := groupPositions[key]; ok {
				t.GroupOrder = position
			} else {
				if t.GroupOrder == 0 {
					maxPosition++
					t.GroupOrder = maxPosition
				}
				groupPositions[key] = t.GroupOrder
			}
		} else {
			t.GroupOrder = 0
		}
	}
	orderGroups(s.templates)
	for _, t := range s.templates {
		if t.ID == "" || strings.TrimSpace(t.Name) == "" {
			return nil, errors.New("ungültige Vorlagen-Datei")
		}
		if err := validateBrowserAlarm(t.Alarm); err != nil {
			return nil, fmt.Errorf("Vorlage %s: %w", t.Name, err)
		}
		if _, err := parseDuration(t.Duration); err != nil {
			return nil, fmt.Errorf("ungültige Vorlage %s: %w", t.Name, err)
		}
	}
	return s, nil
}
