package engine

import (
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/intel"
)

func TestLongSequenceWindows(t *testing.T) {
	rules := intel.Rules{Sequences: []intel.Sequence{
		{Name: "long_order", Signals: []string{"robots", "spec", "panel"}, Seconds: 3600, Weight: 12},
		{Name: "short_order", Signals: []string{"robots", "spec"}, Seconds: 30, Weight: 5},
	}}
	for _, tc := range []struct {
		name           string
		age            time.Duration
		restore, fires bool
	}{
		{"multiple windows", 2 * time.Minute, false, true},
		{"resume partial match", 45 * time.Minute, true, true},
		{"expired before restore", time.Hour + time.Second, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newEngine := func() *Engine {
				return &Engine{Key: []byte("local-test"), Rules: rules, Mode: "observe"}
			}
			e := newEngine()
			visit := func(path string) Decision {
				return e.Decide(httptest.NewRequest("GET", path, nil), "")
			}
			id := visit("/robots.txt").ID
			c := e.clients["id:"+id]
			// Age the scoring window independently of the sequence deadline.
			c.window = time.Now().Add(-31 * time.Second)
			c.score = 25
			if d := visit("/openapi.json"); d.Score != 0 || len(d.Signals) != 0 {
				t.Fatalf("short progress or score survived reset: %+v", d)
			}
			if len(c.long) != 1 {
				t.Fatalf("expected one partial sequence, got %v", c.long)
			}
			for key, p := range c.long {
				p.Since = time.Now().Add(-tc.age)
				c.long[key] = p
			}
			c.window = time.Now().Add(-31 * time.Second)
			if tc.restore {
				dir := t.TempDir()
				if err := e.Save(dir); err != nil {
					t.Fatal(err)
				}
				e = newEngine()
				if err := e.Restore(dir); err != nil {
					t.Fatal(err)
				}
			}
			var want []string
			score := 0
			if tc.fires {
				want, score = []string{"long_order"}, 12
			}
			if d := visit("/admin"); d.ID != id || !slices.Equal(d.Signals, want) || d.Score != score {
				t.Fatalf("final decision %+v; want ID %s, signals %v, score %d", d, id, want, score)
			}
		})
	}
}
