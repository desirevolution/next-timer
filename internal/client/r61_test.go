package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

func TestStrictLocalRejectsRemoteCommandsWithoutNetwork(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "unexpected request", 500)
	}))
	defer srv.Close()
	old := serverURL
	SetServerURL(srv.URL)
	defer SetServerURL(old)
	for _, args := range [][]string{{"stop", "2"}, {"pause", "2"}, {"resume"}, {"start", "Kaffee"}, {"#1"}, {"ls"}, {"watch"}, {"favorite", "add", "5m", "Tee"}, {"favorite", "rm", "Tee"}, {"add", "+1m"}, {"-2m"}} {
		if err := RunWithClientOptions(args, Options{Local: true}); err == nil || !strings.Contains(err.Error(), "nur das Dashboard") {
			t.Errorf("%v: expected local-only error, got %v", args, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("unexpected server requests: %d", calls.Load())
	}
}

func TestResumeSelectsUniquePausedTimer(t *testing.T) {
	s := protocol.Snapshot{FocusID: "running", Timers: []protocol.TimerView{
		{ID: "running", Status: "running"}, {ID: "paused", Status: "paused"},
	}}
	v, err := mainTimer(s, "", true)
	if err != nil || v.ID != "paused" {
		t.Fatalf("resume: %v %v", v, err)
	}
	s.Timers = append(s.Timers, protocol.TimerView{ID: "also-paused", Status: "paused"})
	if _, err := mainTimer(s, "", true); err == nil {
		t.Fatal("ambiguous paused selection")
	}
	v, err = mainTimer(s, "also-paused", true)
	if err != nil || v.ID != "also-paused" {
		t.Fatalf("explicit resume: %v %v", v, err)
	}
	s.Timers = s.Timers[:1]
	if _, err := mainTimer(s, "", true); err == nil {
		t.Fatal("resume selected a running timer")
	}
}

func TestExactIDAndUniquePrefixes(t *testing.T) {
	s := protocol.Snapshot{Timers: []protocol.TimerView{
		{ID: "abcd1", Name: "abcd3"}, {ID: "abcd2", Name: "abcd3"}, {ID: "abcd3", Name: "Tee"},
	}}
	for _, sel := range []string{"abcd3", "Tee"} {
		v, err := mainTimer(s, sel, false)
		if err != nil || v.ID != "abcd3" {
			t.Fatalf("%s: %v %v", sel, v, err)
		}
	}
	if _, err := mainTimer(s, "abcd", false); err == nil {
		t.Fatal("ambiguous prefix accepted")
	}
	s.Timers = append(s.Timers, protocol.TimerView{ID: "pqrs567"})
	if v, err := mainTimer(s, "pqrs", false); err != nil || v.ID != "pqrs567" {
		t.Fatalf("prefix %v %v", v, err)
	}
}

func TestLocalAdjustmentKeepsRepeatableDuration(t *testing.T) {
	s := &localStore{}
	tm := s.create(168*time.Hour, "Long")
	if err := s.control(tm.ID, "pause", ""); err != nil {
		t.Fatal(err)
	}
	// Simulate elapsed time, enough for a positive delta to fit the rest
	// limit while exceeding the total duration limit.
	s.timers[0].timer.RemainingMS = (167 * time.Hour).Milliseconds()
	before := s.snapshot()[0]
	for _, delta := range []string{"+1m", "+169h", "-1ms", "0s", "-2562047h"} {
		if err := s.control(tm.ID, "adjust", delta); err == nil {
			t.Fatalf("accepted %s", delta)
		}
		got := s.snapshot()[0]
		if got.DurationMS != before.DurationMS || got.RemainingMS != before.RemainingMS || got.Status != before.Status {
			t.Fatal("rejected action changed timer")
		}
	}
	if err := s.control(tm.ID, "stop", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDuration(s.completed().Duration); err != nil {
		t.Fatal(err)
	}
}

func TestCleanupDoesNotStopUnknownOrOfflineTimer(t *testing.T) {
	for _, offline := range []bool{false, true} {
		var posts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" {
				posts.Add(1)
			}
			if offline {
				http.Error(w, "unavailable", 503)
				return
			}
			fmt.Fprint(w, `{"timers":[{"id":"replacement","status":"running"}]}`)
		}))
		old := serverURL
		SetServerURL(srv.URL)
		err := stopOwnedServerTimer("original")
		SetServerURL(old)
		srv.Close()
		if (err != nil) != offline || posts.Load() != 0 {
			t.Fatalf("offline=%v, err=%v, posts=%d", offline, err, posts.Load())
		}
	}
}

func TestDisplayTimerIDUsesUniquePrefix(t *testing.T) {
	s := protocol.Snapshot{Timers: []protocol.TimerView{
		{ID: "abcdefaa234567ab"}, {ID: "abcdefba234567ab"}, {ID: "L1"},
	}}
	for _, pair := range [][2]string{{"abcdefaa234567ab", "abcdefa"}, {"abcdefba234567ab", "abcdefb"}, {"L1", "L1"}} {
		if got := displayTimerID(s, pair[0]); got != pair[1] {
			t.Fatalf("ID %s: %s", pair[0], got)
		}
	}
}
