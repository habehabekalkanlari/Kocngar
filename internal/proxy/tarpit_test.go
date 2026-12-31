package proxy

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestTarpitCampaignReservations(t *testing.T) {
	s := &Shield{Slots: make(chan struct{}, 4), CampaignWait: 5 * time.Second}
	a, _ := s.reserveWait("a", time.Second, false)
	b, _ := s.reserveWait("a", time.Second, false)
	if d, _ := s.reserveWait("a", time.Second, false); d != 0 {
		t.Fatal("third concurrent wait admitted")
	}
	s.finishWait("a", a, a)
	s.finishWait("a", b, b)
	d, _ := s.reserveWait("a", 6*time.Second, false)
	if d != 3*time.Second {
		t.Fatalf("remaining budget %v", d)
	}
	s.finishWait("a", d, d)
	if d, _ := s.reserveWait("a", time.Second, false); d != 0 {
		t.Fatal("exhausted budget admitted")
	}
	other, _ := s.reserveWait("b", 6*time.Second, false)
	if other != 5*time.Second {
		t.Fatal("unrelated session charged")
	}
	// Only the oldest charge expires; the rest must still count.
	s.limits.campaigns["a"].history[0].until = time.Now().Add(-time.Second)
	d, _ = s.reserveWait("a", 5*time.Second, false)
	if d != time.Second {
		t.Fatalf("rolling budget %v", d)
	}
	s.finishWait("a", d, d)
	s.limits.cleanup(time.Now().Add(2 * time.Minute))
	if len(s.limits.campaigns) != 1 || s.limits.campaigns["b"] == nil {
		t.Fatal("cleanup must retain only active session")
	}
	s.finishWait("b", other, 0)
}

func TestTarpitDelivery(t *testing.T) {
	s := &Shield{Slots: make(chan struct{}, 4), Max: 8 * time.Millisecond}
	response := decoy.Response{Type: "application/json", Code: 200, Body: strings.Repeat("x", 1027)}
	send := func(method string, step int, id string) *httptest.ResponseRecorder {
		t.Helper()
		var ev report.Event
		ev.State, ev.Score, ev.Step, ev.ID = "burn", 95, step, id
		out := httptest.NewRecorder()
		s.deliver(&recorder{ResponseWriter: out}, httptest.NewRequest(method, "/", nil), &ev, response)
		want := response.Body
		if method == "HEAD" {
			want = ""
		}
		if out.Code != response.Code || out.Header().Get("Content-Type") != response.Type || out.Body.String() != want {
			t.Fatal("response shape changed")
		}
		return out
	}
	send("GET", 1, "a")
	if s.limits.delayed != 0 {
		t.Fatal("first diversion delayed")
	}
	if !send("GET", 2, "a").Flushed {
		t.Fatal("expected streaming")
	}
	for range 3 {
		s.Slots <- struct{}{}
	}
	if send("GET", 2, "b").Flushed {
		t.Fatal("streamed under pressure")
	}
	s.Slots <- struct{}{}
	send("GET", 3, "a")
	response.Code = 429
	send("HEAD", 2, "c")
	stats := s.TarpitStats().(map[string]any)
	if stats["occupied"] != 4 || stats["capacity"] != 4 || stats["delayed"] != int64(2) ||
		stats["shed"] != int64(3) || stats["wait_ms"].(int64) <= 0 {
		t.Fatalf("unexpected stats %v", stats)
	}
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (w *deadlineRecorder) SetWriteDeadline(d time.Time) error {
	w.deadline = d
	return nil
}

func TestTarpitDeadline(t *testing.T) {
	s := &Shield{Slots: make(chan struct{}, 1), Max: time.Second}
	var ev report.Event
	ev.State, ev.Score, ev.Step, ev.ID = "burn", 100, 10, "a"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
	out := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	w := &recorder{ResponseWriter: out}
	s.deliver(w, r, &ev, decoy.Response{Code: 200, Body: "body"})
	deadline, _ := ctx.Deadline()
	if w.code != 499 || out.Body.Len() != 0 || len(s.Slots) != 0 || !out.deadline.Equal(deadline) {
		t.Fatalf("deadline %v, status %d, bytes %d, slots %d", out.deadline, w.code, out.Body.Len(), len(s.Slots))
	}
}
