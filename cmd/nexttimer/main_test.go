package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

func TestCommandArgs(t *testing.T) {
	for _, tc := range []struct{ in, want []string }{
		{[]string{"--lang", "en", "-2m", "a7k3"}, []string{"--lang", "en", "--", "-2m", "a7k3"}},
		{[]string{"-2m", "a7k3"}, []string{"--", "-2m", "a7k3"}},
		{[]string{"--url", "http://host", "-2m", "a7k3"}, []string{"--url", "http://host", "--", "-2m", "a7k3"}},
		{[]string{"--url=http://host", "-2m"}, []string{"--url=http://host", "--", "-2m"}},
		{[]string{"add", "-2m", "a7k3"}, []string{"add", "-2m", "a7k3"}},
		{[]string{"--", "-2m"}, []string{"--", "-2m"}},
		{[]string{"--typo", "-2m"}, []string{"--typo", "--", "-2m"}},
	} {
		if got := commandArgs(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%v: %v", tc.in, got)
		}
	}
}

func TestShellNegativeDelta(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var deltas []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/state":
			fmt.Fprint(w, `{"timers":[{"id":"a7k3abcdefgh","status":"running"}]}`)
		case "POST /api/timers/a7k3abcdefgh/adjust":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			mu.Lock()
			deltas = append(deltas, body["delta"])
			mu.Unlock()
			fmt.Fprint(w, `{}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	for _, args := range [][]string{{"-2m", "a7k3"}, {"add", "-2m", "a7k3"}} {
		if err := run(append([]string{"--url", srv.URL}, args...)); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(deltas, []string{"-2m", "-2m"}) {
		t.Fatalf("deltas: %v", deltas)
	}
}
