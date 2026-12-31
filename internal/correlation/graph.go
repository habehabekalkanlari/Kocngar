// Package correlation reports evidence shared by campaigns, never identities.
package correlation

import (
	"math/bits"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

const (
	capacity = 512
	ttl      = 15 * time.Minute
)

type campaign struct {
	id, issuer string
	until      time.Time
	routes     [5]byte
	rare       uint16
}

// Graph is ready for concurrent use at its zero value.
type Graph struct {
	exchangeMu sync.Mutex
	peers      []peerCampaign // immutable snapshot, published under mu
	mu         sync.Mutex
	nodes      [capacity]campaign
	index      map[string]int
	next       int
	latest     time.Time
}

func validID(s string) bool {
	return len(s) == 24 && strings.Trim(s, "0123456789abcdef") == ""
}

var routes = [...]string{"staging", "approval", "history", "manifest", "repo", "backup", "admin", "docs", "api", "archive"}
var signals = [...]string{"route_jump", "parameter_jump", "denied_walk", "auth_sequence", "iteration", "breadth", "mutation", "burst_retry"}

// Observe consumes the engine's verified Source, never a request marker.
func (g *Graph) Observe(d engine.Decision, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if now.After(g.latest) {
		g.latest = now
	}
	if !validID(d.ID) || !now.Add(ttl).After(g.latest) {
		return
	}
	if g.index == nil {
		g.index = make(map[string]int, capacity)
	}
	i, ok := g.index[d.ID]
	if !ok {
		i = g.next
		g.next = (i + 1) % capacity
		delete(g.index, g.nodes[i].id)
	}
	c := &g.nodes[i]
	if !ok || !c.until.After(g.latest) {
		id := strings.Clone(d.ID)
		*c = campaign{id: id, until: now.Add(ttl)}
		g.index[id] = i
	} else if now.Before(c.until.Add(-ttl)) {
		return
	}
	if len(d.Source) > 24 && d.Source[24] == '_' && validID(d.Source[:24]) && d.Source[:24] != d.ID {
		c.issuer = strings.Clone(d.Source[:24])
	}
	for _, s := range d.Signals[:min(32, len(d.Signals))] {
		for j, name := range signals {
			if s == name {
				c.rare |= 1 << j
			}
		}
	}
	if len(d.FirstRoutes) > 0 {
		c.routes = [5]byte{}
		for _, r := range d.FirstRoutes[:min(5, len(d.FirstRoutes))] {
			c.visit(r)
		}
	} else {
		c.visit(d.Route)
	}
}

func (c *campaign) visit(route string) {
	for i, name := range routes {
		if route != name {
			continue
		}
		code := byte(i + 1)
		for j, r := range c.routes {
			if r == code {
				return
			}
			if r == 0 {
				c.routes[j] = code
				return
			}
		}
	}
}

// Match three distinct first visits in order, allowing intervening routes.
func ordered(a, b [5]byte) bool {
	var common [6][6]byte
	for i, r := range a {
		for j, s := range b {
			if r != 0 && r == s {
				common[i+1][j+1] = common[i][j] + 1
			} else {
				common[i+1][j+1] = max(common[i][j+1], common[i+1][j])
			}
		}
	}
	return common[5][5] >= 3
}

type link struct {
	ID         string   `json:"id"`
	Confidence string   `json:"confidence"`
	Reasons    []string `json:"reasons"`
}

func compare(a, b *campaign) link {
	var reasons []string
	switch {
	case a.issuer == b.id || b.issuer == a.id:
		reasons = append(reasons, "verified marker from peer campaign")
	case a.issuer != "" && a.issuer == b.issuer:
		reasons = append(reasons, "same verified marker issuer")
	}
	if bits.OnesCount16(a.rare&b.rare) >= 2 {
		reasons = append(reasons, "multiple shared rare signals")
	}
	if len(reasons) > 0 && ordered(a.routes, b.routes) {
		reasons = append(reasons, "three shared routes in order")
	}
	tier := "medium"
	if len(reasons) == 3 {
		tier = "high"
	}
	return link{b.id, tier, reasons}
}

func (g *Graph) Related(id string) any {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := []link{}
	if !validID(id) {
		return out
	}
	i, ok := g.index[id]
	now := maxTime(g.latest, time.Now())
	if !ok || !g.nodes[i].until.After(now) {
		return out
	}
	for j := range g.nodes {
		b := &g.nodes[j]
		if j != i && b.until.After(now) {
			if l := compare(&g.nodes[i], b); len(l.Reasons) >= 2 {
				out = append(out, l)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Reasons) != len(out[j].Reasons) {
			return len(out[i].Reasons) > len(out[j].Reasons)
		}
		return out[i].ID < out[j].ID
	})
	return out[:min(16, len(out))]
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (g *Graph) Stats() any {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := maxTime(g.latest, time.Now())
	active := 0
	for i := range g.nodes {
		if g.nodes[i].until.After(now) {
			active++
		}
	}
	return map[string]int{"campaigns": active, "capacity": capacity, "ttl_seconds": int(ttl / time.Second)}
}
