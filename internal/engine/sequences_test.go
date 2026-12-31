package engine

import (
	"slices"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/intel"
)

func TestClientSequences(t *testing.T) {
	rule := intel.Sequence{Name: "ordered", Signals: []string{"a", "b", "c"}, Seconds: 5, Weight: 12}
	start := time.Unix(1700000000, 0)
	const s = time.Second
	type request struct {
		at      time.Duration
		signals []string
		fires   bool
	}
	for _, tc := range []struct {
		name     string
		requests []request
	}{
		{"requires order and includes the deadline", []request{
			{0, []string{"b"}, false},
			{s, []string{"a"}, false},
			{2 * s, []string{"c"}, false},
			{3 * s, []string{"b"}, false},
			{6 * s, []string{"c"}, true},
		}},
		{"expires from first step and can restart", []request{
			{0, []string{"a"}, false},
			{4 * s, []string{"b"}, false},
			{5*s + time.Nanosecond, []string{"c"}, false},
			{6 * s, []string{"a"}, false},
			{7 * s, []string{"b"}, false},
			{8 * s, []string{"c"}, true},
		}},
		{"advances at most once per request", []request{
			{0, []string{"a", "b", "c"}, false},
			{s, []string{"c"}, false},
			{2 * s, []string{"b", "c"}, false},
			{3 * s, []string{"c"}, true},
		}},
		{"fires once per scoring window", []request{
			{0, []string{"a"}, false},
			{s, []string{"b"}, false},
			{2 * s, []string{"c"}, true},
			{10 * s, []string{"a"}, false},
			{11 * s, []string{"b"}, false},
			{12 * s, []string{"c"}, false},
			{31 * s, []string{"a"}, false},
			{32 * s, []string{"b"}, false},
			{33 * s, []string{"c"}, true},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := client{window: start}
			for _, req := range tc.requests {
				now := start.Add(req.at)
				// Decide resets sequence progress when the scoring window rolls over.
				if now.Sub(c.window) > 30*s {
					c.window = now
					c.progress = nil
				}
				d := Decision{Signals: slices.Clone(req.signals)}
				wantSignals, wantScore := req.signals, c.score
				if req.fires {
					wantSignals = append(wantSignals, rule.Name)
					wantScore += rule.Weight
				}
				c.sequences([]intel.Sequence{rule}, &d, now)
				if !slices.Equal(d.Signals, wantSignals) || c.score != wantScore {
					t.Fatalf("at %v: signals %v, score %d; want %v, %d", req.at, d.Signals, c.score, wantSignals, wantScore)
				}
			}
		})
	}
}
