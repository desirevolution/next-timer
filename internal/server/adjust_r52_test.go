package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The web dialog uses the existing signed-delta route. Keep its absolute
// duration limits and its normal expiration path independent of UI preview.
func TestWebSignedAdjustment(t *testing.T) {
	s := makeService(t)
	h := API{Service: s}.Handler()
	adjust := func(id, delta string, want int) TimerView {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/timers/"+id+"/adjust", strings.NewReader(`{"delta":"`+delta+`"}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("adjust %s: %d %s", delta, rec.Code, rec.Body.String())
		}
		var view TimerView
		if want == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
				t.Fatal(err)
			}
		}
		return view
	}
	a := s.Start("A", 3*time.Minute)
	s.mu.Lock()
	s.timers[a.ID].Status = "paused"
	s.timers[a.ID].Remaining = 3 * time.Minute
	s.mu.Unlock()
	b := s.Start("B", 168*time.Hour)
	v := adjust(a.ID, "+2m30s", http.StatusOK)
	if v.RemainingMS != 330000 || v.DurationMS != 330000 || v.Status != "paused" {
		t.Fatalf("unexpected adjustment %+v", v)
	}
	for _, d := range []string{"+1m", "+169h", "+999ms"} {
		adjust(b.ID, d, http.StatusBadRequest)
	}
	v = adjust(a.ID, "-168h", http.StatusOK)
	if v.Status != "finished" || v.RemainingMS != 0 {
		t.Fatalf("expected regular completion %+v", v)
	}
	adjust(a.ID, "+1m", http.StatusBadRequest)
	if repeat, err := s.RepeatLast(); err != nil || repeat.Name != "A" || repeat.DurationMS != 330000 {
		t.Fatalf("repeat %+v %v", repeat, err)
	}
}
