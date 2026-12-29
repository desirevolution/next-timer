package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/desirevolution/next-timer/internal/protocol"
)

func TestR62CommandsAndNoUnexpectedWrites(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	var writes []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.Method == "GET" {
			fmt.Fprint(w, `{"templates":[{"id":"f2","name":"Second","shortcut":"0","duration":"5m"},{"id":"f1","name":"First","shortcut":"3","duration":"1m"},{"id":"f3","name":"Unassigned","duration":"2m"},{"id":"fl","name":"Local","shortcut":"1","duration":"3m","browser_only":true}],"timers":[{"id":"a7k3aaaa","status":"running"},{"id":"a7k3bbbb","status":"running"}]}`)
			return
		}
		var body map[string]string
		if r.ContentLength > 0 {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
		}
		if r.URL.Path == "/api/timers/quick" && body["input"] != "#0" && body["input"] != "#3" {
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":"unassigned shortcut"}`)
			return
		}
		writes = append(writes, body)
		switch r.URL.Path {
		case "/api/timers/next/stop":
			w.WriteHeader(http.StatusNoContent)
		default:
			fmt.Fprint(w, `{"id":"new-timer","name":"Started","duration_ms":1000,"status":"running"}`)
		}
	}))
	defer server.Close()
	old := serverURL
	SetServerURL(server.URL)
	defer SetServerURL(old)
	for _, cmd := range [][]string{{"1h", "30m", "Workshop"}, {"run", "1.0009s", "Grüße"}, {"#0"}, {"start", "#3"}, {"start", "First"}, {"repeat"}} {
		if err := RunWithClientOptions(cmd, Options{Detach: true}); err != nil {
			t.Fatalf("%v: %v", cmd, err)
		}
	}
	if err := Run([]string{"stop-next"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	gotPath := append([]string(nil), requests...)
	gotWrites := append([]map[string]string(nil), writes...)
	mu.Unlock()
	wantPath := []string{"POST /api/timers", "POST /api/timers", "POST /api/timers/quick", "POST /api/timers/quick", "GET /api/state", "POST /api/timers", "POST /api/repeat", "POST /api/timers/next/stop"}
	wantWrites := []map[string]string{{"name": "Workshop", "duration": "1h30m0s"}, {"name": "Grüße", "duration": "1.001s"}, {"input": "#0"}, {"input": "#3"}, {"template_id": "f1"}, nil, nil}
	if !reflect.DeepEqual(gotPath, wantPath) || !reflect.DeepEqual(gotWrites, wantWrites) {
		t.Fatalf("requests=%v writes=%v", gotPath, gotWrites)
	}
	for _, cmd := range [][]string{{"#2"}, {"start", "#1"}, {"repeat", "extra"}, {"run", "#3"}, {"169h"}, {"5m", strings.Repeat("ä", 81)}} {
		if err := RunWithClientOptions(cmd, Options{Detach: true}); err == nil {
			t.Fatalf("accepted %v", cmd)
		}
	}
	for _, cmd := range [][]string{{"pause", "#1"}, {"favorite", "rm", "#3"}, {"watch", "--compact", "#1"}, {"-2m", "a7k3"}, {"add", "--2m"}, {"stop-next", "extra"}, {"repeat"}} {
		if err := Run(cmd); err == nil {
			t.Fatalf("accepted %v", cmd)
		}
	}
	if err := RunWithClientOptions([]string{"repeat"}, Options{Local: true}); err == nil {
		t.Fatal("local repeat contacted server")
	}
	if err := RunWithClientOptions([]string{"repeat"}, Options{Detach: true, KeepRunning: true}); err == nil {
		t.Fatal("contradictory flags")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(writes) != len(wantWrites) {
		t.Fatalf("rejected command wrote: %v", writes)
	}
}

func TestR62TUIConfiguredShortcutsAndSharedInput(t *testing.T) {
	m := sampleTUI()
	m.locals = &localStore{}
	m.snap.Templates = []protocol.Template{
		{ID: "never", Name: "Unassigned", Duration: "1m", BrowserOnly: true},
		{ID: "zero", Name: "Zero", Duration: "5m", Shortcut: "0", BrowserOnly: true},
		{ID: "three", Name: "Three", Duration: "3m", Shortcut: "3", BrowserOnly: true},
	}
	for _, w := range []int{90, 120} {
		m.width = w
		if !strings.Contains(renderTUI(m), "Zero") {
			t.Fatalf("missing favorite at %d", w)
		}
	}
	if next, cmd := updated(m, "1"); cmd != nil || !strings.Contains(next.message, "#1") {
		t.Fatal("unassigned shortcut did not report error")
	}
	_, cmd := updated(m, "0")
	msg := cmd().(actionMsg)
	if msg.err != nil || msg.started == nil || msg.started.Name != "Zero" || !msg.started.Local {
		t.Fatalf("wrong shortcut: %+v", msg)
	}
	next, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: '3', Text: "3", Mod: tea.ModAlt}))
	_ = next
	if cmd == nil {
		t.Fatal("Alt+3 did not dispatch")
	}
	msg = cmd().(actionMsg)
	if msg.err != nil || msg.started.Name != "Three" || !msg.stayInOverview {
		t.Fatalf("alt shortcut: %+v", msg)
	}
	for _, input := range []string{"!1h 30m Workshop", "#0"} {
		msg = createCmd(input, m.snap.Templates, m.locals, false, true)().(actionMsg)
		if msg.err != nil || msg.started == nil || !msg.started.Local || !msg.stayInOverview {
			t.Fatalf("input %q: %+v", input, msg)
		}
		if strings.HasPrefix(input, "!") && (msg.started.DurationMS != 5400000 || msg.started.Name != "Workshop") {
			t.Fatalf("parse mismatch: %+v", msg.started)
		}
	}
	for _, input := range []string{"!#0", "#1", "!169h", "!1s " + strings.Repeat("ä", 81)} {
		if msg := createCmd(input, m.snap.Templates, m.locals, false, false)().(actionMsg); msg.err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	if msg := createCmd("#0", m.snap.Templates, m.locals, true, false)().(actionMsg); msg.err == nil {
		t.Fatal("local mode accepted server shortcut")
	}
}
