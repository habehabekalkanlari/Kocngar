// Package baseline reports unusual route transitions without changing decisions.
package baseline

import (
	"hash/maphash"
	"sync"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

const (
	warmup      = 50
	maxJourneys = 4096
	lifetime    = 15 * time.Minute
)

// Keep labels independent of request data, including in snapshots.
var routes = [...]string{"other", "docs", "api", "admin", "repo", "backup", "archive", "manifest", "history", "approval", "staging"}

type journey struct {
	last    time.Time
	prev    int
	sampled uint16
	tainted bool
}

type row struct {
	Samples uint64 `json:"samples"`
	Unusual uint64 `json:"unusual"`
	next    [len(routes)]uint64
}

// Model learns the distribution of next routes for each origin. Its zero value is ready.
type Model struct {
	mu     sync.Mutex
	seed   maphash.Seed
	active map[uint64]journey
	sweep  time.Time
	rows   [len(routes)]row
}

func (m *Model) Observe(d engine.Decision) {
	if d.ID == "" || len(d.ID) > 128 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if m.active == nil {
		m.active = make(map[uint64]journey)
		m.seed = maphash.MakeSeed()
	}
	if !now.Before(m.sweep) {
		for key, j := range m.active {
			if now.Sub(j.last) >= lifetime {
				delete(m.active, key)
			}
		}
		m.sweep = now.Add(time.Minute)
	}
	key := maphash.String(m.seed, d.ID)
	j, exists := m.active[key]
	if !exists && len(m.active) >= maxJourneys {
		return // Never evict a live journey to reset its sampling budget.
	}
	if now.Sub(j.last) >= lifetime {
		j = journey{prev: -1}
	}
	j.last = now
	to := -1
	for i, name := range routes {
		if d.Route == name {
			to = i
			break
		}
	}
	clean := d.State == "observe" && d.Score == 0 && len(d.Signals) == 0 && d.Writes == 0
	j.tainted = j.tainted || !clean || to < 0
	if j.prev >= 0 && to >= 0 {
		r := &m.rows[j.prev]
		// Score before training. Even excluded traffic can generate advisories.
		if r.Samples >= warmup && r.next[to]*100 < r.Samples {
			r.Unusual++
		}
		// One vote per journey per origin prevents loops dominating the fit.
		bit := uint16(1) << j.prev
		if !j.tainted && j.sampled&bit == 0 {
			j.sampled |= bit
			r.Samples++
			r.next[to]++
		}
	}
	j.prev = to
	m.active[key] = j
}

// Stats returns a detached snapshot grouped by origin route.
func (m *Model) Stats() any {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]row)
	for i, r := range m.rows {
		if r.Samples > 0 {
			out[routes[i]] = r
		}
	}
	return out
}
