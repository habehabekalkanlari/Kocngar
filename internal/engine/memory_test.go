package engine

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMemoryMultiHourDetection(t *testing.T) {
	var m MemoryState
	now := time.Unix(1700000000, 0)
	for i := range 9 {
		m.Record(now, []string{"sensitive"}, []string{"repo", "backup"}[i%2])
		if i == 0 && m.Carry(now) != 0 {
			t.Fatal("isolated exposure earned carry")
		}
		now = now.Add(20 * time.Minute)
	}
	if got := m.Carry(now); got < 70 || got > 75 {
		t.Fatalf("after three hours of probes: carry = %d", got)
	}
	if got := m.Carry(now.Add(time.Hour)); got >= 70 || got <= 0 {
		t.Fatalf("expected partial decay, got %d", got)
	}
	if m.Carry(now.Add(7*time.Hour)) != 0 {
		t.Fatal("stale evidence survived")
	}
}

func TestMemoryNormalJourney(t *testing.T) {
	var m MemoryState
	now := time.Unix(1700000000, 0)
	for range 30 {
		m.Record(now, []string{"tooling", "robots", "sitemap", "spec"}, "docs")
		m.Record(now, []string{"sensitive", "panel", "auth_retry", "auth_sequence"}, "admin")
		m.Record(now, []string{"exploration", "snapshot"}, "backup")
		m.Record(now, nil, "api")
		now = now.Add(10 * time.Minute)
	}
	if m != (MemoryState{}) {
		t.Fatalf("normal journey left evidence: %+v", m)
	}
}

func TestMemoryStrongSignals(t *testing.T) {
	now := time.Unix(1700000000, 0)
	for _, signal := range []string{"auth_failures", "walking", "iteration"} {
		var m, restored MemoryState
		m.Record(now, []string{signal}, "admin")
		if m.Carry(now.Add(time.Minute)) == 0 {
			t.Fatalf("%s did not persist across windows", signal)
		}
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &restored); err != nil || restored != m {
			t.Fatalf("memory round trip: %+v, %v", restored, err)
		}
	}
}
