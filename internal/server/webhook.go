package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"
)

// AlarmWebhook delivers exactly one event type: timer.finished.
// It does not block the timer engine and has intentionally no generic hooks.
type AlarmWebhook struct {
	url         string
	includeBody bool
	http        *http.Client
}

func NewAlarmWebhook(url string, includeBody bool) *AlarmWebhook {
	return &AlarmWebhook{url: url, includeBody: includeBody, http: &http.Client{Timeout: 4 * time.Second}}
}

func (h *AlarmWebhook) send(ctx context.Context, timer TimerView) error {
	var body io.Reader
	if h.includeBody {
		when := time.UnixMilli(timer.FinishedAtMS).UTC().Format(time.RFC3339Nano)
		payload := struct {
			Event     string    `json:"event"`
			EventID   string    `json:"event_id"`
			Timestamp string    `json:"timestamp"`
			Timer     TimerView `json:"timer"`
		}{
			Event:     "timer.finished",
			EventID:   timer.ID + "-" + strconv.FormatInt(timer.FinishedAtMS, 10),
			Timestamp: when,
			Timer:     timer,
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, body)
	if err != nil {
		return err
	}
	if h.includeBody {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	response, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, response)
	}
	return nil
}

const webhookQueueSize = 64

// A slow receiver must never prevent timer actions or evict earlier alarms.
func (s *Service) enqueueFinishLocked(timer TimerView) {
	for queue := range s.finishQueues {
		select {
		case queue <- timer:
		default:
			log.Printf("Timer-Alarm-WebHook: Warteschlange voll, Alarm verworfen (ID=%s, finished_at_ms=%d)", timer.ID, timer.FinishedAtMS)
		}
	}
}

// Start registers synchronously so the first HTTP request cannot race setup.
// Each destination consumes only completed timers, in publication order.
func (h *AlarmWebhook) Start(ctx context.Context, s *Service) <-chan struct{} {
	queue := make(chan TimerView, webhookQueueSize)
	done := make(chan struct{})
	s.mu.Lock()
	if s.finishQueues == nil {
		s.finishQueues = make(map[chan TimerView]struct{})
	}
	s.finishQueues[queue] = struct{}{}
	s.mu.Unlock()
	go func() {
		defer close(done)
		defer func() {
			s.mu.Lock()
			delete(s.finishQueues, queue)
			s.mu.Unlock()
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case timer := <-queue:
				if ctx.Err() != nil {
					return
				}
				if err := h.send(ctx, timer); err != nil && ctx.Err() == nil {
					log.Printf("Timer-Alarm-WebHook (ID=%s): %v", timer.ID, err)
				}
			}
		}
	}()
	return done
}
