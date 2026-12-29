package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

// Transport switches are controlled by the test server, not by arbitrary
// delays in the implementation. Short intervals exercise the production loop.
func TestLiveSnapshotsFallbackRecoveryAndCancel(t *testing.T) {
	var phase atomic.Int32
	var polls, streams, activeStreams, activePolls atomic.Int32
	cut := make(chan struct{})
	slowStarted := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	timing := liveTiming{interval: 100 * time.Millisecond, handshake: 150 * time.Millisecond, idle: 250 * time.Millisecond}
	snapshot := func(id string) protocol.Snapshot {
		return protocol.Snapshot{ServerNowMS: time.Now().UnixMilli(), FocusID: id, Timers: []protocol.TimerView{{ID: id, Status: "running"}}}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/events":
			streams.Add(1)
			activeStreams.Add(1)
			defer activeStreams.Add(-1)
			p := phase.Load()
			if p == 1 || p == 2 || p == 3 {
				http.Error(w, "SSE unavailable", 503)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			id := "first"
			if p == 4 {
				id = "recovered"
			}
			// CRLF and multi-line SSE data; comments are not snapshots.
			data, _ := json.Marshal(protocol.Event{Type: "snapshot", State: snapshot(id)})
			fmt.Fprintf(w, ": hello\r\nevent: state\r\ndata: %s\r\n\r\n", data)
			w.(http.Flusher).Flush()
			ping := time.NewTicker(30 * time.Millisecond)
			defer ping.Stop()
			for {
				if p == 0 {
					select {
					case <-cut:
						return
					default:
					}
				}
				select {
				case <-r.Context().Done():
					return
				case <-ping.C:
					fmt.Fprint(w, ": ping\n\n")
					w.(http.Flusher).Flush()
				}
			}
		case "/api/state":
			polls.Add(1)
			activePolls.Add(1)
			defer activePolls.Add(-1)
			switch phase.Load() {
			case 2:
				http.Error(w, "offline", 503)
				return
			case 3:
				select {
				case slowStarted <- struct{}{}:
				default:
				}
				<-r.Context().Done()
				select {
				case canceled <- struct{}{}:
				default:
				}
				return
			default:
				json.NewEncoder(w).Encode(snapshot("poll"))
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	old := serverURL
	SetServerURL(server.URL)
	defer SetServerURL(old)
	ctx, cancel := context.WithCancel(context.Background())
	updates := liveSnapshots(ctx, timing)
	defer func() {
		cancel()
		for range updates {
		}
	}()
	await := func(mode connectionMode, id string) {
		t.Helper()
		timeout := time.After(4 * time.Second)
		for {
			select {
			case msg, ok := <-updates:
				if !ok {
					t.Fatal("transport closed unexpectedly")
				}
				if msg.mode == mode && (id == "" || msg.snap.FocusID == id) {
					return
				}
			case <-timeout:
				t.Fatalf("timed out waiting for %v %s", mode, id)
			}
		}
	}
	await(connLive, "first")
	// SSE remains alive beyond inactivity threshold with pings and no polling.
	time.Sleep(350 * time.Millisecond)
	if polls.Load() != 0 || streams.Load() != 1 {
		t.Fatalf("healthy SSE: %d REST, %d SSE", polls.Load(), streams.Load())
	}
	phase.Store(1)
	close(cut)
	await(connREST, "poll")
	await(connREST, "poll")
	if polls.Load() < 2 {
		t.Fatal("fallback did not poll")
	}
	phase.Store(2)
	await(connOffline, "")
	// During fallback a poll is blocked, and an SSE retry recovers. No stale
	// poll result can override the fresh snapshot, even after cancellation.
	phase.Store(3)
	// Keep SSE unavailable while HTTP poll is blocked.
	// phase 3 SSE handler should fail until phase 4.
	slowTimeout := time.After(4 * time.Second)
waitSlow:
	for {
		select {
		case <-slowStarted:
			break waitSlow
		case <-updates:
		case <-slowTimeout:
			t.Fatal("missing blocked poll")
		}
	}
	phase.Store(4)
	await(connLive, "recovered")
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("REST poll not canceled")
	}
	before := polls.Load()
	time.Sleep(350 * time.Millisecond)
	if polls.Load() != before {
		t.Fatal("polling continued after SSE recovery")
	}
	cancel()
	for range updates {
	}
	// HTTP handlers can finish just after the client workers return.
	deadline := time.Now().Add(time.Second)
	for (activeStreams.Load() != 0 || activePolls.Load() != 0) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if activeStreams.Load() != 0 || activePolls.Load() != 0 {
		t.Fatal("requests leaked on cancel")
	}
}

func TestLiveSnapshotsSilentSSEFallsBack(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/events" {
			attempts.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, ": no state yet\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		json.NewEncoder(w).Encode(protocol.Snapshot{ServerNowMS: time.Now().UnixMilli()})
	}))
	defer server.Close()
	old := serverURL
	SetServerURL(server.URL)
	defer SetServerURL(old)
	ctx, cancel := context.WithCancel(context.Background())
	updates := liveSnapshots(ctx, liveTiming{100 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond})
	defer func() {
		cancel()
		for range updates {
		}
	}()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case msg := <-updates:
			if msg.mode == connREST && msg.err == nil {
				if attempts.Load() == 0 {
					t.Fatal("SSE not attempted")
				}
				return
			}
		case <-timeout:
			t.Fatal("silent stream prevented REST fallback")
		}
	}
}

func TestLiveSSEIdleAfterFirstSnapshot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: state\ndata: {\"state\":{\"server_now_ms\":%d}}\n\n", time.Now().UnixMilli())
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	old := serverURL
	SetServerURL(server.URL)
	defer SetServerURL(old)
	emitted := false
	start := time.Now()
	err := readSSE(context.Background(), liveTiming{time.Second, 200 * time.Millisecond, 100 * time.Millisecond}, func(msg snapshotMsg) bool { emitted = true; return true })
	if !emitted || err == nil || time.Since(start) > time.Second {
		t.Fatalf("idle timeout: emitted=%v err=%v duration=%s", emitted, err, time.Since(start))
	}
}

func TestOfflineTUIKeepsStateAndRejectsServerActions(t *testing.T) {
	m := sampleTUI()
	m.remote = m.snap
	m.locals = &localStore{}
	m = m.newWatch("2")
	next, cmd := m.Update(snapshotMsg{err: fmt.Errorf("offline"), mode: connOffline, statusOnly: true})
	m = next.(tuiModel)
	if cmd != nil || m.connection != connOffline || findTimer(m.snap, "2") == nil {
		t.Fatal("offline snapshot discarded cached data or exited")
	}
	// Countdown at zero must not claim completion or trigger cleanup.
	m.snap.Timers[0].DeadlineMS = m.now.Add(-time.Second).UnixMilli()
	m.remote = m.snap
	next, _ = m.Update(pulseMsg(m.now.Add(time.Second)))
	m = next.(tuiModel)
	if !m.doneSince.IsZero() || !m.awaitingConfirmation(m.snap.Timers[0]) || !strings.Contains(renderTUI(m), "Bestätigung ausstehend") {
		t.Fatal("zero offline interpreted as completion")
	}
	for _, k := range []string{"p", "+", "-", "r"} {
		next, cmd := updated(m, k)
		if cmd != nil || !strings.Contains(next.message, "offline") {
			t.Fatalf("offline command %s dispatched", k)
		}
	}
	next, cmd = updated(m, "esc")
	m = next.(tuiModel)
	m.section = favoritesSection
	if _, cmd = updated(m, "1"); cmd != nil {
		t.Fatal("remote favorite launched offline")
	}
	if _, err := m.planStart("1m Server"); err == nil {
		t.Fatal("remote start launched offline")
	}
	plan, err := m.planStart("!1m Local")
	if err != nil {
		t.Fatal(err)
	}
	msg := plan.command(m.locals, true)().(actionMsg)
	if msg.err != nil || msg.started == nil || !msg.started.Local {
		t.Fatal("local start blocked")
	}
	next, _ = m.Update(msg)
	m = next.(tuiModel)
	if findTimer(m.snap, msg.started.ID) == nil {
		t.Fatal("local timer missing")
	}
	if _, cmd = m.control(msg.started.ID, "pause", ""); cmd == nil || cmd().(actionMsg).err != nil {
		t.Fatal("local action blocked")
	}
	m = m.newWatch("2")
	fresh := protocol.Snapshot{ServerNowMS: time.Now().UnixMilli()}
	next, _ = m.Update(snapshotMsg{snap: fresh, mode: connLive})
	m = next.(tuiModel)
	if !m.doneSince.IsZero() || m.mode != overviewMode || !strings.Contains(m.message, "Abschluss unbekannt") {
		t.Fatal("missing timer falsely confirmed completed")
	}
	if findTimer(m.snap, msg.started.ID) == nil {
		t.Fatal("local timer lost on reconnect")
	}
}

func TestTimerClockDomainsAndFocus(t *testing.T) {
	now := time.Now()
	for _, skew := range []time.Duration{-120 * time.Second, 120 * time.Second} {
		serverNow := now.Add(skew)
		remote := protocol.Snapshot{ServerNowMS: serverNow.UnixMilli(), FocusID: "server", Timers: []protocol.TimerView{
			{ID: "server", Status: "running", DeadlineMS: serverNow.Add(30 * time.Second).UnixMilli()},
			{ID: "paused", Status: "paused", RemainingMS: 44000},
		}}
		local := protocol.TimerView{ID: "L1", Local: true, Status: "running", DeadlineMS: now.Add(time.Minute).UnixMilli()}
		merged := mergeLocal(remote, []protocol.TimerView{local}, skew)
		m := tuiModel{now: now, skew: skew, snap: merged}
		if merged.FocusID != "server" {
			t.Fatalf("wrong focus at skew %s: %s", skew, merged.FocusID)
		}
		if got := m.remaining(local); got < 59*time.Second || got > time.Minute {
			t.Fatalf("local clock %s at skew %s", got, skew)
		}
		if got := m.remaining(remote.Timers[0]); got < 29*time.Second || got > 30*time.Second {
			t.Fatalf("server clock %s", got)
		}
		if got := m.remaining(remote.Timers[1]); got != 44*time.Second {
			t.Fatalf("paused clock %s", got)
		}
		if remote.FocusID != "server" || len(remote.Timers) != 2 {
			t.Fatal("merge mutated server state")
		}
	}
}
