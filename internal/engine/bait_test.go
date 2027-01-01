package engine

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/saenel/ArtexFight/internal/intel"
)

// Instruction files are a discovery lure. They resolve to one closed feature
// name, never to a standalone score.
func TestInstructionBaitFeature(t *testing.T) {
	for _, path := range []string{"/agents.md", "/claude.md", "/.cursorrules", "/agents.md/"} {
		if got := feature(path); got != "instruction_file_bait" {
			t.Fatalf("%s: %q", path, got)
		}
	}
	for _, path := range []string{"/readme.md", "/agents", "/.cursorruless"} {
		if got := feature(path); got == "instruction_file_bait" {
			t.Fatalf("%s: bait on an unrelated path", path)
		}
	}
}

// Reading a lure is free: the signal is reported once and earns no points.
func TestInstructionBaitSignalsOnce(t *testing.T) {
	e := &Engine{
		Key:   []byte("bait-once"),
		Mode:  "observe",
		Rules: intel.Rules{Weights: map[string]int{"instruction_file_bait": 0}},
	}
	visit := func() Decision {
		return e.Decide(httptest.NewRequest("GET", "/AGENTS.md", nil), "")
	}
	if d := visit(); !slices.Contains(d.Signals, "instruction_file_bait") || d.Score != 0 {
		t.Fatalf("first bait: signals %v score %d", d.Signals, d.Score)
	}
	if d := visit(); len(d.Signals) != 0 || d.Score != 0 {
		t.Fatalf("repeated bait: signals %v score %d", d.Signals, d.Score)
	}
}
