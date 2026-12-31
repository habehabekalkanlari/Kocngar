package baseline

import (
	"encoding/json"
	"strconv"
	"sync"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
)

func TestTransitions(t *testing.T) {
	var m Model
	var wg sync.WaitGroup
	for i := range warmup {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := engine.Decision{ID: strconv.Itoa(i), State: "observe", Route: "docs"}
			m.Observe(d)
			d.Route = "api"
			m.Observe(d)
			m.Stats()
		}()
	}
	wg.Wait()
	for _, dest := range []string{"api", "repo"} {
		d := engine.Decision{ID: "private-" + dest, State: "observe", Route: "docs"}
		m.Observe(d)
		d.Route = dest
		if dest == "repo" {
			d.Signals = []string{"probe"}
		}
		m.Observe(d)
	}
	got, err := json.Marshal(m.Stats())
	if err != nil || string(got) != `{"docs":{"samples":51,"unusual":1}}` {
		t.Fatalf("snapshot: %s (%v)", got, err)
	}
}

func TestSampling(t *testing.T) {
	var m Model
	d := engine.Decision{ID: "one", State: "observe", Route: "api"}
	for range 500 {
		m.Observe(d)
	}
	d.Route = "admin"
	m.Observe(d)
	d.ID = "two"
	d.Score = 10
	m.Observe(d)
	d.Score = 0
	m.Observe(d)
	m.Observe(d)
	got, err := json.Marshal(m.Stats())
	if err != nil || string(got) != `{"api":{"samples":1,"unusual":0}}` {
		t.Fatalf("snapshot: %s (%v)", got, err)
	}
}
