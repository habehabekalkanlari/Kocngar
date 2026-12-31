package engine

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWorkflowEvidence(t *testing.T) {
	for _, code := range []int{200, 403} {
		var w workflow
		seen := map[string]int{}
		now := time.Now()
		visit := func(path string) {
			r := httptest.NewRequest("GET", path, nil)
			w.track(r, path, path, code, now, func(s string) { seen[s]++ })
			now = now.Add(time.Millisecond)
		}
		visit("/.env")
		visit("/.git/head")
		for i := 1; i <= 6; i++ {
			visit(fmt.Sprintf("/api/orders/%d", i))
		}
		for i := 1; i <= 3; i++ {
			visit(fmt.Sprintf("/api/orders/%d", i*20000))
		}
		for range 9 {
			visit("/api/orders/60000")
		}
		if code == 200 && len(seen) > 0 {
			t.Fatal(seen)
		}
		if code == 403 && len(seen) != 4 {
			t.Fatal(seen)
		}
	}
}

func TestPressureStillScores(t *testing.T) {
	e := Engine{Key: []byte("local-key"), Mode: "decoy", Limits: Thresholds{40, 70, 90}, clients: map[string]*client{}}
	e.Rules.Weights = map[string]int{"canary": 100}
	occupied := &client{last: time.Now()}
	for i := range 60001 {
		e.clients[fmt.Sprint(i)] = occupied
	}
	r := httptest.NewRequest("GET", "/", nil)
	d := e.Decide(r, "verified")
	if d.State != "burn" || e.Decide(r, "").ID != d.ID || e.Pressure.Load() != 2 {
		t.Fatal(d)
	}
	r.Header.Set("User-Agent", "independent browser")
	if e.Decide(r, "").State != "observe" {
		t.Fatal("overflow merged unrelated clients")
	}
}
