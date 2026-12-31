package correlation

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

const testKey = "0123456789abcdef0123456789abcdef"

func exchange(t *testing.T, g *Graph, dir, node string) {
	t.Helper()
	if err := g.Exchange(dir, node, testKey); err != nil {
		t.Fatal(err)
	}
}

func TestExchangeAdvisory(t *testing.T) {
	dir := t.TempDir()
	var left, right Graph
	now := time.Now()
	workflow := []string{"admin", "docs", "api"}
	left.Observe(engine.Decision{ID: a, FirstRoutes: workflow}, now)
	right.Observe(engine.Decision{ID: b, FirstRoutes: workflow}, now)
	exchange(t, &left, dir, "left")
	exchange(t, &right, dir, "right")
	if got := right.Remote(b).([]remoteLink); len(got) != 0 {
		t.Fatal(got)
	}
	right.Observe(engine.Decision{ID: b, Source: a + "_record_1"}, now)
	got := right.Remote(b).([]remoteLink)
	if len(got) != 1 || got[0].Node != "left" || got[0].ID != a || got[0].Confidence != "medium" {
		t.Fatal(got)
	}
	if len(right.Related(b).([]link)) != 0 {
		t.Fatal("peer evidence entered local graph")
	}
	exchange(t, &right, dir, "right")
	rows := readPeer(filepath.Join(dir, prefix+"right"), "right", testKey, time.Now())
	if len(rows) != 1 || rows[0].id != b {
		t.Fatal("unexpected re-export", rows)
	}
}

func TestExchangeTamperAndAge(t *testing.T) {
	dir := t.TempDir()
	var left, right Graph
	now := time.Now()
	for id, g := range map[string]*Graph{a: &left, b: &right} {
		g.Observe(engine.Decision{ID: id, FirstRoutes: []string{"repo", "backup", "docs"}, Signals: []string{"mutation", "iteration"}}, now)
	}
	exchange(t, &left, dir, "left")
	exchange(t, &right, dir, "right")
	if len(right.Remote(b).([]remoteLink)) != 1 {
		t.Fatal("expected match")
	}
	path := filepath.Join(dir, prefix+"left")
	if len(readPeer(path, "other", testKey, now)) != 0 || len(readPeer(path, "left", testKey, time.Now().Add(maxAge))) != 0 {
		t.Fatal("accepted renamed or expired snapshot")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 1
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	exchange(t, &right, dir, "right")
	if got := right.Remote(b).([]remoteLink); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestFullSnapshot(t *testing.T) {
	var g Graph
	now := time.Now()
	for i := range capacity {
		g.Observe(engine.Decision{ID: fmt.Sprintf("%024x", i), Source: a + "_record_1", FirstRoutes: []string{"archive", "api", "docs", "admin", "repo"}, Signals: signals[:]}, now)
	}
	dir := t.TempDir()
	exchange(t, &g, dir, "full")
	if n := len(readPeer(filepath.Join(dir, prefix+"full"), "full", testKey, time.Now())); n != capacity {
		t.Fatal(n)
	}
}
