package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

// Only one transport supplies the current snapshot at a time. A status-only
// update intentionally does not replace the last known state.
type connectionMode uint8

const (
	connLive connectionMode = iota
	connConnecting
	connREST
	connOffline
)

func (m connectionMode) online() bool { return m == connLive || m == connREST }
func (m connectionMode) label() string {
	switch m {
	case connLive:
		return tr("● Verbunden", "● Connected")
	case connREST:
		return "● REST-Fallback"
	case connOffline:
		return "● Offline"
	default:
		return tr("● Prüfe Verbindung", "● Connecting")
	}
}

type snapshotMsg struct {
	snap                    protocol.Snapshot
	err                     error
	requestedAt, receivedAt time.Time
	mode                    connectionMode
	statusOnly              bool
}

func (s snapshotMsg) skew() time.Duration {
	received := s.receivedAt
	if received.IsZero() {
		received = time.Now()
	}
	midpoint := received
	if !s.requestedAt.IsZero() {
		midpoint = s.requestedAt.Add(received.Sub(s.requestedAt) / 2)
	}
	return time.UnixMilli(s.snap.ServerNowMS).Sub(midpoint)
}

type liveTiming struct{ interval, handshake, idle time.Duration }

var defaultLiveTiming = liveTiming{5 * time.Second, 4 * time.Second, 35 * time.Second}

// Read a bounded SSE stream. A per-connection context, not http.Client.Timeout,
// governs startup and inactivity; comments keep the established stream alive.
func readSSE(parent context.Context, timing liveTiming, emit func(snapshotMsg) bool) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	timeout := time.AfterFunc(timing.handshake, cancel)
	defer timeout.Stop()
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "GET", serverURL+"/api/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	// Preserve the usual transport/proxy settings without the REST deadline.
	streamClient := &http.Client{Transport: client.Transport, CheckRedirect: client.CheckRedirect, Jar: client.Jar}
	res, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || media != "text/event-stream" {
		return fmt.Errorf(tr("SSE nicht verfügbar: HTTP %d (%s)", "SSE unavailable: HTTP %d (%s)"), res.StatusCode, media)
	}
	scanner := bufio.NewScanner(res.Body)
	const limit = 8 * 1024 * 1024
	scanner.Buffer(make([]byte, 4096), limit)
	var event string
	var data strings.Builder
	first := true
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, ":") {
			if !first {
				timeout.Reset(timing.idle)
			}
			continue
		}
		if line == "" {
			if event == "state" && data.Len() > 0 {
				var ev protocol.Event
				if err := json.Unmarshal([]byte(data.String()), &ev); err != nil {
					return err
				}
				if ev.State.ServerNowMS <= 0 {
					return errors.New(tr("SSE ohne gültigen Serverstand", "SSE without a valid server snapshot"))
				}
				received := time.Now()
				requested := received
				if first {
					requested = start
				}
				first = false
				timeout.Reset(timing.idle)
				if !emit(snapshotMsg{snap: ev.State, mode: connLive, requestedAt: requested, receivedAt: received}) {
					return ctx.Err()
				}
			}
			event = ""
			data.Reset()
			continue
		}
		name, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch name {
		case "event":
			event = value
		case "data":
			if data.Len()+len(value)+1 > limit {
				return errors.New(tr("SSE-Ereignis zu groß", "SSE event too large"))
			}
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return io.EOF
}

// A session owns one SSE reader and at most one REST read. When the first
// replacement SSE snapshot arrives, cancel and abandon any outstanding poll
// (even if it completes later). A five-second fallback ticker runs only
// after stream failure, and is stopped immediately on recovery.
func liveSnapshots(parent context.Context, timing liveTiming) <-chan snapshotMsg {
	out := make(chan snapshotMsg)
	go func() {
		defer close(out)
		ctx, cancel := context.WithCancel(parent)
		var workers sync.WaitGroup
		defer func() { cancel(); workers.Wait() }()
		stream := make(chan snapshotMsg)
		send := func(ch chan<- snapshotMsg, msg snapshotMsg) bool {
			select {
			case ch <- msg:
				return true
			case <-ctx.Done():
				return false
			}
		}
		workers.Go(func() {
			for ctx.Err() == nil {
				err := readSSE(ctx, timing, func(s snapshotMsg) bool { return send(stream, s) })
				if ctx.Err() != nil {
					return
				}
				if !send(stream, snapshotMsg{err: err, statusOnly: true, mode: connConnecting}) {
					return
				}
				timer := time.NewTimer(timing.interval)
				select {
				case <-timer.C:
				case <-ctx.Done():
					timer.Stop()
					return
				}
			}
		})
		tick := time.NewTicker(timing.interval)
		tick.Stop()
		defer tick.Stop()
		fallback := false
		var poll <-chan snapshotMsg
		var stopPoll context.CancelFunc
		startPoll := func() {
			if poll != nil {
				return
			}
			readCtx, stop := context.WithCancel(ctx)
			stopPoll = stop
			result := make(chan snapshotMsg, 1)
			poll = result
			workers.Go(func() {
				defer stop()
				started := time.Now()
				s, err := stateContext(readCtx)
				mode := connREST
				if err == nil && s.ServerNowMS <= 0 {
					err = errors.New(tr("REST ohne gültigen Serverstand", "REST without a valid server snapshot"))
				}
				if err != nil {
					mode = connOffline
				}
				result <- snapshotMsg{snap: s, err: err, statusOnly: err != nil, mode: mode, requestedAt: started, receivedAt: time.Now()}
			})
		}
		defer func() {
			if stopPoll != nil {
				stopPoll()
			}
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-stream:
				if msg.err != nil {
					if !fallback {
						fallback = true
						if !send(out, msg) {
							return
						}
						startPoll()
						tick.Reset(timing.interval)
					}
					continue
				}
				fallback = false
				tick.Stop()
				if stopPoll != nil {
					stopPoll()
					stopPoll = nil
				}
				poll = nil // no stale response can be forwarded after SSE recovery
				if !send(out, msg) {
					return
				}
			case <-tick.C:
				if fallback {
					startPoll()
				}
			case msg := <-poll:
				poll = nil
				stopPoll = nil
				if fallback && !send(out, msg) {
					return
				}
			}
		}
	}()
	return out
}
