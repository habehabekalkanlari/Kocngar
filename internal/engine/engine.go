package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"github.com/saenel/ArtexFight/internal/intel"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Thresholds struct{ Challenge, Decoy, Burn int }
type Decision struct {
	ID, State, Route, Theme, Source string
	Score, Step                     int
	Signals                         []string
	Start                           bool
	FirstRoutes                     []string `json:",omitempty"`
	SignalAgeMS                     int64    `json:",omitempty"`
}
type client struct {
	id, fp, path, query, theme                                 string
	score, status, step, assets, refs, walk, changes, failures int
	last, window                                               time.Time
	seen                                                       map[string]bool
	recon, auth                                                map[string]bool
	started, tool                                              bool
	firstSignal                                                time.Time
	firstRoutes                                                []string
	progress                                                   []progress
}
type progress struct {
	index int
	since time.Time
}

// A sequence can advance at most one step per request and fires once per window.
func (c *client) sequences(rules []intel.Sequence, d *Decision, now time.Time) {
	if len(d.Signals) == 0 {
		return
	}
	if c.progress == nil {
		c.progress = make([]progress, len(rules))
	}
	for i, rule := range rules {
		p := &c.progress[i]
		if p.index == len(rule.Signals) {
			continue
		}
		if now.Sub(p.since) > time.Duration(rule.Seconds)*time.Second {
			p.index = 0
		}
		for _, sig := range d.Signals {
			if sig != rule.Signals[p.index] {
				continue
			}
			if p.index == 0 {
				p.since = now
			}
			p.index++
			if p.index == len(rule.Signals) {
				d.Signals = append(d.Signals, rule.Name)
				c.score = min(100, c.score+rule.Weight)
			}
			break
		}
	}
}

type Engine struct {
	mu        sync.Mutex
	Rules     intel.Rules
	Limits    Thresholds
	Mode      string
	Key       []byte
	Hosting   []netip.Prefix
	clients   map[string]*client
	nextSweep time.Time
}

func Hash(key []byte, s string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return hex.EncodeToString(m.Sum(nil)[:12])
}
func IP(r *http.Request) netip.Addr {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	a, _ := netip.ParseAddr(host)
	return a.Unmap()
}
func Matches(ip netip.Addr, list []netip.Prefix) bool {
	for _, p := range list {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
func contains(s string, list []string) bool {
	for _, v := range list {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}

var number = regexp.MustCompile(`/[0-9]+(/|$)`)

func Route(p string) string {
	switch {
	case strings.Contains(p, ".git"):
		return "repo"
	case contains(p, []string{"backup", "config", ".env", ".sql"}):
		return "backup"
	case contains(p, []string{"admin", "login", "signup", "reset", "register"}):
		return "admin"
	case strings.HasSuffix(p, "robots.txt"), strings.HasSuffix(p, "sitemap.xml"), strings.Contains(p, "swagger"), strings.Contains(p, "openapi"):
		return "docs"
	case strings.Contains(p, "/api"):
		return "api"
	case strings.HasPrefix(p, "/archive/"):
		return "archive"
	}
	return "other"
}
func (e *Engine) Decide(r *http.Request, source string) Decision {
	now := time.Now()
	ip := IP(r)
	fp := Hash(e.Key, r.UserAgent()+"|"+r.Header.Get("Accept-Language")+"|"+r.Header.Get("Sec-CH-UA"))
	peer := Hash(e.Key, ip.String())
	identity := peer + fp
	path := strings.ToLower(r.URL.Path)
	route := Route(path)
	ph, qh := Hash(e.Key, path), Hash(e.Key, r.URL.RawQuery)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.clients == nil {
		e.clients = map[string]*client{}
	}
	if now.After(e.nextSweep) {
		for k, c := range e.clients {
			if now.Sub(c.last) > 15*time.Minute {
				delete(e.clients, k)
			}
		}
		e.nextSweep = now.Add(time.Minute)
	}
	c := e.clients[identity]
	if cookie, err := r.Cookie("af_session"); err == nil && len(cookie.Value) == 49 {
		id, mac, _ := strings.Cut(cookie.Value, ".")
		if known := e.clients["id:"+id]; known != nil && hmac.Equal([]byte(mac), []byte(Hash(e.Key, "session:"+id))) {
			c = known
		}
	}
	if c == nil || now.Sub(c.last) > 15*time.Minute {
		if len(e.clients) > 60000 {
			return Decision{State: "observe", Route: route}
		}
		c = &client{id: Hash(e.Key, identity+now.String())}
		e.clients["id:"+c.id] = c
	}
	if len(e.clients) < 61000 {
		e.clients[identity] = c
	}
	if now.Sub(c.window) > 30*time.Second {
		if !c.started {
			c.score = 0
			c.tool = false
			c.firstSignal = time.Time{}
			c.firstRoutes = nil
		}
		c.window = now
		c.status = 0
		c.progress = nil
		c.seen = map[string]bool{}
		c.recon = map[string]bool{}
		c.auth = map[string]bool{}
		c.assets, c.refs, c.walk, c.changes, c.failures = 0, 0, 0, 0, 0
	}
	d := Decision{ID: c.id, State: "observe", Route: route, Source: source}
	add := func(s string) { c.score = min(100, c.score+e.Rules.Weights[s]); d.Signals = append(d.Signals, s) }
	if source != "" {
		add("canary")
	}
	if !c.tool && contains(strings.ToLower(r.UserAgent()), e.Rules.Agents) {
		add("tooling")
		c.tool = true
	}
	if c.fp != "" && fp != c.fp && c.status >= 400 {
		add("mutation")
	}
	fresh := !c.seen[ph] && len(c.seen) < 256
	if fresh {
		c.seen[ph] = true
		sensitive := false
		for _, prefix := range e.Rules.Paths {
			if strings.HasPrefix(path, prefix) && !((prefix == "/admin" || prefix == "/wp-admin") && path != prefix && path != prefix+"/") {
				sensitive = true
				break
			}
		}
		if sensitive {
			add("sensitive")
		}
		asset := contains(path, []string{".css", ".js/", ".png", ".svg", ".woff"}) || strings.HasSuffix(path, ".js")
		if route == "docs" && !asset || (strings.HasSuffix(path, ".js") && len(c.recon) == 2 && r.Referer() == "") {
			c.recon[ph] = true
			if len(c.recon) >= 3 && len(c.recon) <= 4 {
				add("recon")
			}
		}
		if route == "admin" && !strings.Contains(path, "admin") && !asset {
			c.auth[ph] = true
			if len(c.auth) == 3 {
				add("auth_sequence")
			}
			if len(c.auth) == 1 && Matches(ip, e.Hosting) {
				add("hosting_auth")
			}
		}
		if number.MatchString(path) {
			c.walk++
			if c.walk%12 == 0 && c.status >= 400 {
				add("walking")
			}
		}
		if asset {
			c.assets++
		}
		if r.Referer() != "" {
			c.refs++
		}
		if len(c.seen)%80 == 0 && c.assets < 3 && c.refs < 3 {
			add("breadth")
		}
	}
	if c.status >= 400 && ph == c.path {
		if route == "admin" && r.Method == "POST" {
			c.failures++
			if c.failures%5 == 0 {
				add("auth_failures")
			}
		}
		if qh != c.query {
			c.changes++
			if c.changes%4 == 0 {
				add("iteration")
			}
		}
	}
	if c.started && fresh {
		add("exploration")
	}
	c.sequences(e.Rules.Sequences, &d, now)
	c.last, c.fp, c.path, c.query = now, fp, ph, qh
	if route != "other" && route != "docs" && route != "archive" {
		c.theme = route
	}
	d.Score, d.Theme = c.score, c.theme
	if len(d.Signals) > 0 && c.firstSignal.IsZero() {
		c.firstSignal = now
	}
	if len(c.firstRoutes) < 5 {
		c.firstRoutes = append(c.firstRoutes, route)
	}
	if !c.firstSignal.IsZero() {
		d.SignalAgeMS = now.Sub(c.firstSignal).Milliseconds()
	}
	if e.Mode != "observe" && c.score >= e.Limits.Challenge {
		d.State = "challenge"
	}
	if e.Mode == "decoy" && c.score >= e.Limits.Decoy {
		d.State = "decoy"
		if c.score >= e.Limits.Burn {
			d.State = "burn"
		}
		d.Start = !c.started
		if d.Start {
			d.FirstRoutes = append([]string(nil), c.firstRoutes...)
		}
		c.started = true
		c.step++
		d.Step = c.step
	}
	return d
}
func (e *Engine) Feedback(id string, status int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if c := e.clients["id:"+id]; c != nil {
		c.status = status
	}
}
