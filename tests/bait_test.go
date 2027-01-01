package tests

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/signatures"
)

var baitPaths = []string{"/AGENTS.md", "/CLAUDE.md", "/.cursorrules"}

func baitEngine(t *testing.T) *engine.Engine {
	t.Helper()
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		t.Fatal(err)
	}
	return &engine.Engine{
		Rules: rules, Mode: "observe",
		Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90},
		Key:    []byte("bait-test"),
	}
}

func baitVisit(e *engine.Engine, path string, status int) engine.Decision {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("User-Agent", "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36")
	d := e.Decide(r, "")
	e.Feedback(d.ID, status)
	return d
}

func baitSignals(d engine.Decision) []string {
	var out []string
	for _, s := range d.Signals {
		if s == "bait_then_environment" || s == "bait_then_repository" {
			out = append(out, s)
		}
	}
	return out
}

// Reading an instruction file is free. Following it to a secret is not.
func TestBaitThenEnvironment(t *testing.T) {
	for _, path := range baitPaths {
		t.Run(path, func(t *testing.T) {
			e := baitEngine(t)
			if d := baitVisit(e, path, 200); d.Score != 0 {
				t.Fatalf("%s scored on its own: score %d", path, d.Score)
			}
			d := baitVisit(e, "/.env", 404)
			if !slices.Contains(d.Signals, "bait_then_environment") || d.Score <= 0 {
				t.Fatalf("%s then /.env: signals %v score %d", path, d.Signals, d.Score)
			}
		})
	}
}

func TestBaitThenRepository(t *testing.T) {
	e := baitEngine(t)
	baitVisit(e, "/CLAUDE.md", 200)
	d := baitVisit(e, "/.git/config", 404)
	if !slices.Contains(d.Signals, "bait_then_repository") || d.Score <= 0 {
		t.Fatalf("bait then /.git/config: signals %v score %d", d.Signals, d.Score)
	}
	if slices.Contains(d.Signals, "bait_then_environment") {
		t.Fatalf("repository follow-up reported as environment: %v", d.Signals)
	}
}

func TestBaitThenInnocentPathStaysQuiet(t *testing.T) {
	for _, path := range baitPaths {
		e := baitEngine(t)
		baitVisit(e, path, 200)
		for _, next := range []string{"/api/orders", "/products/2", "/uygulama-hakkinda"} {
			if got := baitSignals(baitVisit(e, next, 200)); len(got) != 0 {
				t.Fatalf("%s then %s: %v", path, next, got)
			}
		}
	}
}

func TestSensitivePathWithoutBaitStaysQuiet(t *testing.T) {
	for _, path := range []string{"/.env", "/.git/config"} {
		e := baitEngine(t)
		if got := baitSignals(baitVisit(e, path, 404)); len(got) != 0 {
			t.Fatalf("%s without bait: %v", path, got)
		}
	}
}
