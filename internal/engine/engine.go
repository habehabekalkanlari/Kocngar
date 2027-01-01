package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/intel"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Thresholds struct{ Challenge, Decoy, Burn int }
type Decision struct {
	order                           uint64
	PriorWrites                     int      `json:"-"`
	Cluster                         string   `json:",omitempty"`
	Carry                           int      `json:",omitempty"`
	Evidence                        []string `json:",omitempty"`
	Writes                          int      `json:"-"`
	Affinity                        string   `json:",omitempty"`
	ID, State, Route, Theme, Source string
	Score, Step                     int
	Signals                         []string
	Start                           bool
	FirstRoutes                     []string `json:",omitempty"`
	SignalAgeMS                     int64    `json:",omitempty"`
	path                            string
}
type client struct {
	game     *games.State
	order    uint64
	long     map[string]longProgress
	behavior behavior
	Memory   MemoryState
	active   time.Time
	evidence []string
	writes   int
	graph    workflow
	// last is protected by Engine.mu; all other mutable fields use this lock.
	mu                                                         sync.Mutex
	id, fp, path, query, theme                                 string
	score, status, step, assets, refs, walk, changes, failures int
	last, window                                               time.Time
	seen                                                       map[string]bool
	recon, auth                                                map[string]bool
	started, tool                                              bool
	firstSignal                                                time.Time
	firstRoutes                                                []string
	progress                                                   []progress
	interest                                                   map[string]int
	affinity                                                   string
}
type progress struct {
	index int
	since time.Time
}
type longProgress struct {
	Index int
	Since time.Time
}

// A sequence can advance at most one step per request and fires once per window.
func (c *client) sequences(rules []intel.Sequence, d *Decision, now time.Time) {
	if len(d.Signals) == 0 {
		return
	}
	if c.progress == nil {
		c.progress = make([]progress, len(rules))
	}
	// Correlated rules can describe the same request. Record all evidence but
	// apply only the strongest bonus on a single step.
	bonus := 0
	for i, rule := range rules {
		// A signed-in administrator visiting the legacy /admin page is not a
		// login-to-panel takeover sequence.
		if rule.Name == "giris_then_panel" && (d.path == "/admin" || d.path == "/admin/" || d.path == "/wp-admin" || d.path == "/wp-admin/") {
			continue
		}
		p := &c.progress[i]
		if rule.Seconds > 30 {
			// Bind saved partial matches to the exact ordered definition.
			k := rule.Name + ":" + strings.Join(rule.Signals, ",")
			prev := c.long[k]
			if now.Sub(prev.Since) > time.Duration(rule.Seconds)*time.Second || now.Before(prev.Since) {
				prev = longProgress{}
				delete(c.long, k)
			}
			if prev.Index >= len(rule.Signals) {
				continue
			}
			for _, sig := range d.Signals {
				if sig != rule.Signals[prev.Index] {
					continue
				}
				if prev.Index == 0 {
					prev.Since = now
				}
				prev.Index++
				if c.long == nil {
					c.long = make(map[string]longProgress)
				}
				if len(c.long) < intel.MaxSequences || c.long[k].Index != 0 {
					c.long[k] = prev
				}
				if prev.Index == len(rule.Signals) {
					d.Signals = append(d.Signals, rule.Name)
					bonus = max(bonus, rule.Weight)
				}
				break
			}
			continue
		}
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
				bonus = max(bonus, rule.Weight)
			}
			break
		}
	}
	c.score = min(100, c.score+bonus)
}

type Engine struct {
	Pressure atomic.Uint64
	overflow [1024]struct {
		identity string
		c        *client
	}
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

// pathMatches treats configured prefixes as path boundaries, so short probes
// such as /pma do not catch legitimate routes such as /pmap or /pma-magaza.
func pathMatches(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	if prefix == "/admin" || prefix == "/wp-admin" {
		return path == prefix || path == prefix+"/"
	}
	if path == prefix || strings.HasSuffix(prefix, "/") || strings.HasSuffix(prefix, ".") {
		return true
	}
	rest := path[len(prefix):]
	return strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, ".")
}

// PathMatches exposes the read-only path matching semantics for analysis.
func PathMatches(path, prefix string) bool { return pathMatches(path, prefix) }

func Route(p string) string {
	switch {
	case strings.HasPrefix(p, "/staging"):
		return "staging"
	case strings.HasPrefix(p, "/approval") || strings.HasPrefix(p, "/admin/approval"):
		return "approval"
	case strings.HasPrefix(p, "/history") || strings.HasPrefix(p, "/.git/logs/"):
		return "history"
	case strings.HasPrefix(p, "/manifest") || strings.HasPrefix(p, "/backup/manifest"):
		return "manifest"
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

// Route features only advance ordered rules. A visit to one of these pages
// is not by itself an indication of automation.
func feature(p string) string {
	switch strings.TrimSuffix(p, "/") {
	case "/robots.txt":
		return "robots"
	case "/sitemap.xml":
		return "sitemap"
	case "/openapi.json", "/swagger.json", "/api/openapi.json", "/api/docs":
		return "spec"
	case "/.git/head", "/.git/config":
		return "repository"
	case "/.env", "/.env.local", "/.aws/credentials":
		return "environment"
	case "/backup", "/backup.zip", "/dump.sql", "/backup/manifest.json":
		return "snapshot"
	case "/admin", "/wp-admin":
		return "panel"
	case "/signup", "/register":
		return "signup"
	case "/login", "/auth/login":
		return "login"
	case "/reset", "/password-reset", "/forgot-password":
		return "reset"
	case "/yonetim", "/yonetici", "/panel", "/admin-panel":
		return "panel"
	case "/giris", "/uye-girisi", "/kullanici-girisi", "/oturum-ac":
		return "login"
	case "/kayit", "/uye-ol", "/kaydol":
		return "signup"
	case "/sifremi-unuttum", "/sifre-sifirla", "/parola-sifirla":
		return "reset"
	case "/yedek", "/yedekler":
		return "snapshot"
	case "/agents.md", "/claude.md", "/.cursorrules":
		return "instruction_file_bait"
	}
	return ""
}

// Resolve an identity under the registry lock, then score independent clients
// concurrently. Never hold the registry lock while waiting on a client.
func (e *Engine) lookup(identity, session string) *client {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	if e.clients == nil {
		e.clients = map[string]*client{}
	}
	if now.After(e.nextSweep) {
		for k, c := range e.clients {
			if now.Sub(c.last) > 6*time.Hour {
				delete(e.clients, k)
			}
		}
		e.nextSweep = now.Add(time.Minute)
	}
	c := e.clients[identity]
	if session != "" {
		if known := e.clients["id:"+session]; known != nil && now.Sub(known.last) <= 15*time.Minute {
			c = known
		}
	}
	if c == nil || now.Sub(c.last) > 6*time.Hour {
		if len(e.clients) > 60000 {
			// A bounded set of independent overflow slots keeps scoring new
			// visitors without ever sharing evidence across hash collisions.
			e.Pressure.Add(1)
			slot := &e.overflow[(int(identity[0])*31*31+int(identity[1])*31+int(identity[2]))%len(e.overflow)]
			if slot.identity != identity || now.Sub(slot.c.last) > 15*time.Minute {
				slot.identity = identity
				slot.c = &client{id: Hash(e.Key, identity+now.String())}
			}
			slot.c.last = now
			return slot.c
		}
		c = &client{id: Hash(e.Key, identity+now.String())}
		e.clients["id:"+c.id] = c
	}
	// A signed session may roam, but cannot overwrite another active
	// visitor's established fingerprint mapping.
	if prior := e.clients[identity]; len(e.clients) < 61000 && (prior == nil || prior == c || now.Sub(prior.last) > 15*time.Minute) {
		e.clients[identity] = c
	}
	c.last = now
	return c
}
func (e *Engine) Decide(r *http.Request, source string) Decision {
	ip := IP(r)
	fp := Hash(e.Key, r.UserAgent()+"|"+r.Header.Get("Accept-Language")+"|"+r.Header.Get("Sec-CH-UA"))
	peer := Hash(e.Key, ip.String())
	path := strings.ToLower(r.URL.Path)
	route := Route(path)
	ph, qh := Hash(e.Key, path), Hash(e.Key, r.URL.RawQuery)
	var session string
	if cookie, err := r.Cookie("koc_session"); err == nil && len(cookie.Value) == 49 {
		id, mac, _ := strings.Cut(cookie.Value, ".")
		if hmac.Equal([]byte(mac), []byte(Hash(e.Key, "session:"+id))) {
			session = id
		}
	}
	c := e.lookup(peer+fp, session)
	if c == nil {
		return Decision{State: "observe", Route: route}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if !c.active.IsZero() && now.Sub(c.active) > 15*time.Minute {
		c.started = false
		c.step, c.writes = 0, 0
		c.interest, c.theme, c.affinity = nil, "", ""
	}
	c.active = now
	if now.Sub(c.window) > 30*time.Second {
		if !c.started {
			c.score = c.Memory.Carry(now)
			c.evidence = nil
			if c.score > 0 {
				c.evidence = []string{"decayed_intent"}
			}
			c.tool = false
			c.firstSignal = time.Time{}
			c.firstRoutes = nil
		}
		c.window = now
		c.status = 0
		c.graph = workflow{}
		c.progress = nil
		c.seen = map[string]bool{}
		c.recon = map[string]bool{}
		c.auth = map[string]bool{}
		c.assets, c.refs, c.walk, c.changes, c.failures = 0, 0, 0, 0, 0
	}
	d := Decision{ID: c.id, State: "observe", Route: route, Source: source, path: path}
	c.order++
	d.order = c.order
	d.Carry = c.score
	add := func(s string) { c.score = min(100, c.score+e.Rules.Weights[s]); d.Signals = append(d.Signals, s) }
	if source != "" {
		add("canary")
		if !strings.HasPrefix(source, c.id+"_") {
			add("cross_campaign_reuse")
		}
	}
	c.graph.track(r, path, ph, c.status, now, add)
	c.behavior.track(r, path, route, ph, qh, c.status, source, c.id, now, add)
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
			if pathMatches(path, prefix) {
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
	// Do not write neutral navigation features to the incident timeline.
	before := len(d.Signals)
	if f := feature(path); f != "" && fresh {
		d.Signals = append(d.Signals, f)
	}
	if c.status >= 400 && c.status < 500 && ph == c.path && qh != c.query {
		d.Signals = append(d.Signals, "error_edit")
	}
	if c.status == 401 || c.status == 403 {
		if route == "admin" && r.Method == "POST" {
			d.Signals = append(d.Signals, "auth_retry")
		}
	}
	neutralEnd := len(d.Signals)
	c.sequences(e.Rules.Sequences, &d, now)
	d.Signals = append(d.Signals[:before], d.Signals[neutralEnd:]...)
	// Other neutral features stay out of the incident timeline, but a lure that
	// an agent read is worth reporting even though it carries no points.
	if f := feature(path); f == "instruction_file_bait" && fresh {
		d.Signals = append(d.Signals, f)
	}
	if !c.started {
		c.Memory.Record(now, d.Signals, route)
	}
	if len(d.Signals) > 0 {
		c.evidence = append(c.evidence, d.Signals...)
		if len(c.evidence) > 24 {
			c.evidence = c.evidence[len(c.evidence)-24:]
		}
	}
	if c.score > 0 {
		d.Evidence = append([]string(nil), c.evidence...)
	}
	c.fp, c.path, c.query = fp, ph, qh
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
	// Repeated patterns can suggest a distributed campaign. This label is
	// advisory only: never transfer one client's score to another.
	if len(c.firstRoutes) >= 3 && c.score >= e.Limits.Challenge && len(d.Signals) > 0 {
		d.Cluster = Hash(e.Key, "workflow:"+strings.Join(c.firstRoutes, ",")+":"+d.Signals[0]+":"+r.Proto)
	}
	if !c.firstSignal.IsZero() {
		d.SignalAgeMS = now.Sub(c.firstSignal).Milliseconds()
	}
	if e.Mode != "observe" && c.score >= e.Limits.Challenge {
		d.State = "challenge"
	}
	if e.Mode == "decoy" && c.score >= e.Limits.Decoy {
		c.divert(&d, r.Method, e.Limits.Burn)
	}
	return d
}

// Admit is the final handoff to the origin. A concurrent request may have
// crossed the isolation threshold while the caller evaluated resource policy.
// Never hold this lock over origin I/O or replay an already admitted write.
func (e *Engine) Admit(d *Decision, method string) bool {
	if e.Mode != "decoy" || d.ID == "" {
		return true
	}
	c := e.byID(d.ID)
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.started {
		return true
	}
	d.Score = c.score
	d.Signals = append(d.Signals, "concurrent_isolation")
	d.Evidence = append([]string(nil), c.evidence...)
	c.divert(d, method, e.Limits.Burn)
	return false
}

func (c *client) divert(d *Decision, method string, burn int) {
	route, source := d.Route, d.Source
	d.State = "decoy"
	if c.score >= burn {
		d.State = "burn"
	}
	d.Start = !c.started
	if d.Start {
		d.FirstRoutes = append([]string(nil), c.firstRoutes...)
	}
	c.started = true
	c.step++
	d.Step = c.step
	d.PriorWrites = c.writes
	switch method {
	case "POST", "PUT", "PATCH", "DELETE":
		c.writes++
		d.Writes = c.writes
	}
	if c.interest == nil {
		c.interest = map[string]int{}
	}
	if route != "other" && route != "docs" {
		c.interest[route]++
		if source != "" {
			c.interest[route]++
		}
		if c.interest[route] >= c.interest[c.affinity] {
			c.affinity = route
		}
	}
	d.Affinity = c.affinity
}
func (e *Engine) byID(id string) *client {
	e.mu.Lock()
	c := e.clients["id:"+id]
	if c == nil && id != "" && e.Pressure.Load() > 0 {
		for i := range e.overflow {
			if candidate := e.overflow[i].c; candidate != nil && candidate.id == id {
				c = candidate
				break
			}
		}
	}
	e.mu.Unlock()
	return c
}

// WithGame serializes only local state and rendering, never network I/O.
func (e *Engine) WithGame(d Decision, play func(*games.State)) bool {
	if e.Mode != "decoy" || d.Step == 0 {
		return false
	}
	c := e.byID(d.ID)
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.started {
		return false
	}
	if c.game == nil {
		c.game = new(games.State)
	}
	play(c.game)
	return true
}

func (e *Engine) Feedback(id string, status int) {
	e.Complete(Decision{ID: id}, status)
}

// A slow pre-isolation response must not become the status of a newer step.
func (e *Engine) Complete(d Decision, status int) {
	c := e.byID(d.ID)
	if c != nil {
		c.mu.Lock()
		if d.order == 0 || d.order == c.order {
			c.status = status
			b := &c.behavior
			if status >= 400 && status < 500 && (b.failed.IsZero() || b.last.Sub(b.failed) > time.Hour) {
				b.failed, b.failedPath, b.failedQuery = b.last, b.lastPath, b.lastQuery
			}
		}
		c.mu.Unlock()
	}
}
