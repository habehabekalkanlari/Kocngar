package correlation

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

const (
	a = "aaaaaaaaaaaaaaaaaaaaaaaa"
	b = "bbbbbbbbbbbbbbbbbbbbbbbb"
	c = "cccccccccccccccccccccccc"
)

func TestNormalBehindNAT(t *testing.T) {
	var g Graph
	now := time.Now()
	for _, id := range []string{a, b} {
		g.Observe(engine.Decision{ID: id, FirstRoutes: []string{"docs", "admin", "api"}, Signals: []string{"hosting_auth", "tooling", "sensitive", "mutation", "mutation"}}, now)
	}
	if got := g.Related(a).([]link); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestDistributedMarkerAndExpiry(t *testing.T) {
	var g Graph
	now := time.Now()
	g.Observe(engine.Decision{ID: a, FirstRoutes: []string{"repo", "backup", "api"}}, now)
	for _, id := range []string{b, c} {
		g.Observe(engine.Decision{ID: id, Source: a + "_record_1", Signals: []string{"canary", "cross_campaign_reuse"}}, now)
	}
	if got := g.Related(b).([]link); len(got) != 0 {
		t.Fatal(got)
	}
	g.Observe(engine.Decision{ID: b, FirstRoutes: []string{"repo", "admin", "backup", "api"}}, now)
	g.Observe(engine.Decision{ID: c, FirstRoutes: []string{"api", "backup", "repo"}}, now)
	if got := g.Related(b).([]link); len(got) != 1 || got[0].ID != a || got[0].Confidence != "medium" {
		t.Fatal(got)
	}
	for _, id := range []string{b, c} {
		g.Observe(engine.Decision{ID: id, FirstRoutes: []string{"repo", "backup", "api"}, Signals: []string{"parameter_jump", "breadth"}}, now.Add(ttl-time.Second))
	}
	if got := g.Related(b).([]link); len(got) != 2 || got[0].ID != c || got[0].Confidence != "high" || len(got[0].Reasons) != 3 {
		t.Fatal(got)
	}
	g.Observe(engine.Decision{ID: b}, now.Add(ttl))
	if got := g.Related(b).([]link); len(got) != 0 || g.Stats().(map[string]int)["campaigns"] != 1 {
		t.Fatal(got, g.Stats())
	}
}

func TestConcurrentBounds(t *testing.T) {
	var g Graph
	var wg sync.WaitGroup
	now := time.Now()
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range capacity / 2 {
				id := fmt.Sprintf("%024x", worker*capacity+i)
				g.Observe(engine.Decision{ID: id, Signals: []string{"breadth", "mutation"}, FirstRoutes: []string{"docs", "repo", "backup"}}, now)
				if i%64 == 0 {
					g.Related(id)
					g.Stats()
				}
			}
		}()
	}
	wg.Wait()
	if len(g.index) != capacity || len(g.Related(g.nodes[0].id).([]link)) != 16 {
		t.Fatal(g.Stats())
	}
}
