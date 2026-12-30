package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestAlarmWebhookOnlyOnFinish(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	received := make(chan struct{}, 3)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("invalid request: %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Error(err)
		}
		mu.Lock()
		got = append(got, data)
		mu.Unlock()
		received <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()
	s, err := NewService(filepath.Join(t.TempDir(), "templates.json"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	h := NewAlarmWebhook(endpoint.URL, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := h.Start(ctx, s)
	timer := s.Start("Kaffee", time.Minute)
	if _, err := s.Control(timer.ID, "pause", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Control(timer.ID, "resume", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Control(timer.ID, "adjust", -time.Hour); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
	case <-time.After(time.Second):
		t.Fatal("no finished webhook")
	}
	mu.Lock()
	n := len(got)
	p := got[0]
	mu.Unlock()
	if n != 1 || p["event"] != "timer.finished" {
		t.Fatalf("expected only finish event, got %+v", got)
	}
	if p["event_id"] == "" || p["timestamp"] == "" {
		t.Fatalf("missing id/time: %+v", p)
	}
	tm, ok := p["timer"].(map[string]any)
	if !ok || tm["id"] != timer.ID || tm["status"] != "finished" {
		t.Fatalf("bad timer payload: %+v", p)
	}
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	n = len(got)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("duplicate / non-finish webhook, count %d", n)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("webhook did not shut down")
	}
}

func TestAlarmWebhookWithoutBody(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if _, ok := r.Header["Content-Type"]; ok {
			t.Errorf("unexpected Content-Type: %q", r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) != 0 || r.ContentLength != 0 {
			t.Errorf("expected empty body, got %q (length %d): %v", body, r.ContentLength, err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()
	h := NewAlarmWebhook(endpoint.URL, false)
	if err := h.send(context.Background(), TimerView{ID: "1", FinishedAtMS: time.Now().UnixMilli()}); err != nil {
		t.Fatal(err)
	}
}

func TestAlarmWebhookNon2xx(t *testing.T) {
	ep := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer ep.Close()
	h := NewAlarmWebhook(ep.URL, true)
	if err := h.send(context.Background(), TimerView{ID: "1", FinishedAtMS: time.Now().UnixMilli()}); err == nil {
		t.Fatal("HTTP 503 was ignored")
	}
}

func TestSlowWebhookKeepsFinishesDuringStateTraffic(t *testing.T) {
	s, err := NewService(filepath.Join(t.TempDir(), "data"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan string, 8)
	release := make(chan struct{})
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Timer TimerView `json:"timer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		select {
		case received <- payload.Timer.ID:
		case <-r.Context().Done():
			return
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := NewAlarmWebhook(endpoint.URL, true).Start(ctx, s)
	finish := func() string {
		timer := s.Start("alarm", time.Minute)
		if _, err := s.Control(timer.ID, "adjust", -time.Hour); err != nil {
			t.Fatal(err)
		}
		return timer.ID
	}
	expect := func(id string) {
		select {
		case got := <-received:
			if got != id {
				t.Fatalf("got %s, want %s", got, id)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("missing alarm %s", id)
		}
	}
	expect(finish())
	second := finish()
	other := s.Start("other", time.Minute)
	for i := 0; i < 50; i++ {
		for _, action := range []string{"pause", "resume"} {
			if _, err := s.Control(other.ID, action, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.Control(other.ID, "stop", 0); err != nil {
		t.Fatal(err)
	}
	third := finish()
	close(release)
	expect(second)
	expect(third)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker still running")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.finishQueues) != 0 {
		t.Fatal("queue still registered")
	}
}

func TestWebhookOverflowPreservesPendingAlarms(t *testing.T) {
	queue := make(chan TimerView, 1)
	s := Service{finishQueues: map[chan TimerView]struct{}{queue: {}}}
	s.enqueueFinishLocked(TimerView{ID: "first"})
	s.enqueueFinishLocked(TimerView{ID: "second"})
	if got := (<-queue).ID; got != "first" {
		t.Fatalf("lost oldest alarm: %s", got)
	}
}
