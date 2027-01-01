package tests

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestConcurrentSessionTransition(t *testing.T) {
	s, _ := setup(t)
	// One synthetic sensitive-route signal is enough to cross the boundary.
	s.Engine.Limits = engine.Thresholds{Challenge: 20, Decoy: 25, Burn: 90}
	const writes = 48
	events := make(chan report.Event, writes+8)
	s.Add = func(e report.Event) { events <- e }
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-time.After(10 * time.Second):
				t.Error("isolation blocked behind admitted POST")
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})

	hit(s, "/", "Browser")
	id := (<-events).ID
	session := &http.Cookie{Name: "koc_session", Value: id + "." + engine.Hash(s.Engine.Key, "session:"+id)}
	send := func(method, path, agent string) int {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("User-Agent", agent)
		r.AddCookie(session)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	done := make(chan int, 1)
	go func() { done <- send("POST", "/checkout", "Browser") }()
	select {
	case <-entered:
	case code := <-done:
		t.Fatalf("first POST bypassed origin: HTTP %d", code)
	case <-time.After(5 * time.Second):
		t.Fatal("first POST never reached origin")
	}
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()

	// Change fingerprints so continuity depends on the signed session.
	send("GET", "/.env", "Browser B")
	if e := <-events; e.ID != id || !e.Start || e.State != "decoy" {
		t.Fatalf("expected isolation during POST: %+v", e)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range writes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			method := []string{"POST", "PUT", "PATCH", "DELETE"}[i%4]
			if code := send(method, "/checkout", "Browser C"); code >= 500 {
				t.Errorf("%s: HTTP %d", method, code)
			}
		}()
	}
	close(start)
	wg.Wait()
	seen := make(map[int]bool)
	for range writes {
		e := <-events
		if e.ID != id || (e.State != "decoy" && e.State != "burn") || e.Mutation != "checkout" ||
			e.WriteStep < 1 || e.WriteStep > writes || seen[e.WriteStep] {
			t.Fatalf("missing or duplicate shadow write: %+v", e)
		}
		seen[e.WriteStep] = true
	}
	if w := hit(s, "/checkout", "Colleague"); w.Code != http.StatusNoContent {
		t.Fatalf("shared-network user: HTTP %d", w.Code)
	}
	if e := <-events; e.ID == id || e.State != "observe" {
		t.Fatalf("unexpected shared-network isolation: %+v", e)
	}
	unblock()
	if code := <-done; code != http.StatusNoContent {
		t.Fatalf("admitted POST: HTTP %d", code)
	}
	if e := <-events; e.ID != id || e.State != "observe" || e.WriteStep != 0 {
		t.Fatalf("admitted POST reclassified: %+v", e)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("origin writes = %d, want exactly one", n)
	}
}
