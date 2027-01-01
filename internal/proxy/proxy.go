package proxy

import (
	"bytes"
	"crypto/hmac"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/outbound"
	"github.com/saenel/ArtexFight/internal/owner"
	"github.com/saenel/ArtexFight/internal/report"
)

type Shield struct {
	Games        games.Config
	Policy       func(engine.Decision, string, bool, time.Time) (int, string)
	Twin         func(method, path string) (string, bool)
	renderSlots  chan struct{}
	Profile      string
	limits       tarpitLimits
	CampaignWait time.Duration
	Edge         func(*http.Request, engine.Decision, bool)
	Fiction      func(engine.Decision) string
	Access       *owner.Access
	Engine       *engine.Engine
	Allow        []netip.Prefix
	Trusted      []netip.Prefix
	Add          func(report.Event)
	Max          time.Duration
	Owner        string
	Origin       http.Handler
	Slots        chan struct{}
}

func New(target *url.URL, e *engine.Engine) *Shield {
	tr := outbound.Transport(false)
	tr.ResponseHeaderTimeout = 60 * time.Second
	tr.Proxy = nil
	rp := &httputil.ReverseProxy{Transport: tr, Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(target)
		p.Out.Host = p.In.Host
		p.SetXForwarded()
		if p.In.Header.Get("X-Forwarded-Proto") == "https" {
			p.Out.Header.Set("X-Forwarded-Proto", "https")
		}
		p.Out.Header.Del("X-Real-IP")
	}}
	return &Shield{Engine: e, Origin: rp, Slots: make(chan struct{}, 128), renderSlots: make(chan struct{}, 256)}
}

type recorder struct {
	private bool
	http.ResponseWriter
	code      int
	committed bool
	written   int
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *recorder) WriteHeader(code int) {
	if w.committed {
		return
	}
	if code >= 200 || code == 101 {
		if w.private {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Del("CDN-Cache-Control")
			w.Header().Del("Surrogate-Control")
		}
		w.code = code
		w.committed = true
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *recorder) Write(b []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(200)
	}
	n, err := w.ResponseWriter.Write(b)
	w.written += n
	return n, err
}

// Recover before any response or upstream side effect. Never retry a write.
func (s *Shield) decide(r *http.Request) (d engine.Decision, err error) {
	defer func() {
		if recover() != nil {
			log.Print("risk engine unavailable; passing through")
			d = engine.Decision{State: "observe"}
		}
	}()
	text := r.URL.RequestURI() + " " + r.Header.Get("Authorization") + " " + r.Header.Get("X-Api-Key")
	if r.Body != nil && r.ContentLength > 0 && r.ContentLength <= 8192 && r.Header.Get("Expect") == "" {
		body, err := io.ReadAll(io.LimitReader(r.Body, r.ContentLength))
		if err != nil || int64(len(body)) != r.ContentLength {
			return d, io.ErrUnexpectedEOF
		}
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), r.Body), r.Body}
		text += " " + string(body)
	}
	return s.Engine.Decide(r, decoy.LiveSource(s.Engine.Key, text)), nil
}

func stripMetadata(h http.Header) {
	for name := range h {
		key := strings.ReplaceAll(strings.ToLower(name), "_", "-")
		switch key {
		case "af-authorized", "af-edge-asn", "af-edge-ja4", "forwarded", "via", "x-real-ip", "x-af-peer", "client-ip", "x-client-ip",
			"x-proxyuser-ip", "x-envoy-external-address", "x-azure-clientip", "x-appengine-user-ip",
			"x-host", "x-scheme", "x-forwarded", "x-proxy-url", "front-end-https",
			"true-client-ip", "cf-connecting-ip", "cf-connecting-ipv6", "fastly-client-ip",
			"x-cluster-client-ip", "x-remote-ip", "x-remote-addr", "x-originating-ip",
			"x-http-method", "x-http-method-override", "x-method-override", "x-url-scheme":
			delete(h, name)
		default:
			if strings.HasPrefix(key, "x-forwarded-") || strings.HasPrefix(key, "forwarded-") ||
				strings.HasPrefix(key, "x-original-") || strings.HasPrefix(key, "x-rewrite-") {
				delete(h, name)
			}
		}
	}
}

// net/http parses wire framing. Reject inconsistent parsed requests before routing.
func (s *Shield) prepare(r *http.Request, local bool) bool {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || peer.Addr().Zone() != "" || peer.Addr().Unmap().IsUnspecified() {
		return false
	}
	if len(r.Header.Values("Transfer-Encoding")) != 0 ||
		(len(r.TransferEncoding) != 0 && (len(r.TransferEncoding) != 1 ||
			r.TransferEncoding[0] != "chunked" || r.ContentLength != -1)) {
		return false
	}
	if lengths := r.Header.Values("Content-Length"); len(lengths) != 0 {
		n, err := strconv.ParseUint(lengths[0], 10, 63)
		if len(lengths) != 1 || err != nil || int64(n) != r.ContentLength {
			return false
		}
	}
	client := peer.Addr().Unmap()
	var proto []string
	if local || engine.Matches(client, s.Trusted) {
		address := r.Header.Values("X-Real-IP")
		if local {
			if !client.IsLoopback() {
				return false
			}
			address = r.Header.Values("X-AF-Peer")
		} else {
			proto = r.Header.Values("X-Forwarded-Proto")
		}
		if len(address) != 1 || len(proto) > 1 {
			return false
		}
		ip, err := netip.ParseAddr(address[0])
		if err != nil || ip.Zone() != "" || ip.Unmap().IsUnspecified() || ip.Unmap().IsMulticast() {
			return false
		}
		r.RemoteAddr = netip.AddrPortFrom(ip.Unmap(), 0).String()
	}
	stripMetadata(r.Header)
	stripMetadata(r.Trailer)
	if len(proto) == 1 {
		if proto[0] != "http" && proto[0] != "https" {
			return false
		}
		r.Header.Set("X-Forwarded-Proto", proto[0])
	}
	return true
}

func (s *Shield) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var attrs http.Header
	if (s.Edge != nil || s.Policy != nil) && engine.Matches(engine.IP(r), s.Trusted) {
		attrs = http.Header{}
		for _, name := range []string{"AF-Edge-ASN", "AF-Edge-JA4", "AF-Authorized"} {
			if values := r.Header.Values(name); len(values) == 1 {
				attrs.Set(name, values[0])
			}
		}
	}
	if !s.prepare(r, false) {
		http.Error(w, "invalid request metadata", http.StatusBadRequest)
		return
	}
	s.handle(w, r, s.Origin, attrs)
}

// Middleware is a local-only decision endpoint. It has no origin access.
func (s *Shield) Middleware(w http.ResponseWriter, r *http.Request) {
	if !s.prepare(r, true) {
		http.Error(w, "invalid peer", 400)
		return
	}
	s.handle(w, r, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), nil)
}
func (s *Shield) handle(w http.ResponseWriter, r *http.Request, pass http.Handler, attrs http.Header) {
	key := s.Engine.Key
	if r.URL.Path == "/.well-known/"+strings.Join([]string{"af", "owner"}, "-") {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/.well-known/koc-owner" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
		if s.Owner != "" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<!doctype html><html lang="tr"><meta charset="utf-8"><title>Sahip erişimi</title><form method="post"><label>Sahip anahtarı <input type="password" name="key" required></label><button>Bu bendim</button></form>`)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		authorized := s.Owner != "" && hmac.Equal([]byte(r.PostFormValue("key")), []byte(s.Owner))
		if !authorized && s.Access != nil && r.Method == "POST" {
			authorized = s.Access.Redeem(r.PostFormValue("ticket"), r.Host)
		}
		if r.Method != "POST" || !authorized {
			http.NotFound(w, r)
			return
		}
		expires := strconv.FormatInt(time.Now().Unix()+900, 10)
		http.SetCookie(w, &http.Cookie{Name: "koc_owner", Value: expires + "." + engine.Hash(key, "owner:"+expires), Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 900})
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/", 303)
		return
	}
	ip := engine.IP(r)
	bypass := engine.Matches(ip, s.Allow) || s.Access != nil && s.Access.Allowed(ip)
	if c, err := r.Cookie("koc_owner"); err == nil && (s.Owner != "" || s.Access != nil) {
		exp, mac, _ := strings.Cut(c.Value, ".")
		until, _ := strconv.ParseInt(exp, 10, 64)
		bypass = bypass || until > time.Now().Unix() && hmac.Equal([]byte(mac), []byte(engine.Hash(key, "owner:"+exp)))
	}
	var kept []string
	strip := false
	for _, line := range r.Header.Values("Cookie") {
		for _, pair := range strings.Split(line, ";") {
			pair = strings.TrimSpace(pair)
			if !strings.HasPrefix(pair, "koc_owner=") && !strings.HasPrefix(pair, "koc_session=") {
				kept = append(kept, pair)
			} else {
				strip = true
			}
		}
	}
	d := engine.Decision{State: "observe", Route: "allowlisted"}
	if !bypass {
		var err error
		d, err = s.decide(r)
		if err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}
	if strip {
		r.Header.Del("Cookie")
	}
	if strip && len(kept) > 0 {
		r.Header.Set("Cookie", strings.Join(kept, "; "))
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(0, min(1000000, page))
	method := r.Method
	switch method {
	case "GET", "POST", "PUT", "HEAD", "DELETE", "PATCH", "OPTIONS":
	default:
		method = "OTHER"
	}
	policyCode := 0
	if d.State == "observe" && s.Engine.Mode != "observe" && s.Policy != nil {
		code, reason := s.Policy(d, r.URL.Path, attrs.Get("AF-Authorized") == "1", time.Now())
		if code != 0 {
			policyCode = code
			d.State = "challenge"
			d.Signals = append(d.Signals, reason)
		}
	}
	if d.State == "observe" {
		s.Engine.Admit(&d, method)
	}
	agent, agentScore, _ := report.Fingerprint(r.UserAgent(), r.Header)
	ev := report.Event{View: decoy.View{Decision: d, Page: page, Post: method == "POST", Head: method == "HEAD"}, Method: method, At: time.Now().UTC(), PathHash: engine.Hash(key, r.URL.Path), Path: r.URL.Path, Phase: report.Phase(r.URL.Path, d.Signals), Agent: agent, AgentScore: agentScore}
	rw := &recorder{ResponseWriter: w, code: 200, private: d.State != "observe" || bypass || strip || d.Score > 0 && s.Engine.Mode != "observe"}
	defer func() {
		ev.Status = rw.code
		// Rendered decoys already know their size. Pass-through and plain
		// error replies are measured by what actually left the process.
		if ev.BodySize == 0 {
			ev.BodySize = rw.written
		}
		s.Engine.Complete(d, rw.code)
		if s.Add != nil {
			s.Add(ev)
		}
	}()
	if d.Score > 0 && s.Engine.Mode != "observe" {
		w.Header().Set("Cache-Control", "private, no-store")
		http.SetCookie(w, &http.Cookie{Name: "koc_session", Value: d.ID + "." + engine.Hash(key, "session:"+d.ID), Path: "/", MaxAge: 900, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	}
	if d.State == "observe" {
		pass.ServeHTTP(rw, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if d.State == "challenge" {
		if policyCode == 403 {
			http.Error(rw, "Authorization required.", 403)
			return
		}
		w.Header().Set("Retry-After", "30")
		http.Error(rw, "Request paused. Please retry later.", 429)
		return
	}
	if s.Edge != nil && attrs != nil {
		attrs.Del("AF-Authorized")
		s.Edge(&http.Request{Header: attrs}, d, true)
	}
	ev.Profile, ev.Epoch = s.Profile, ev.At.Unix()/900
	ev.Revision = d.PriorWrites
	if s.Twin != nil {
		ev.Twin, _ = s.Twin(method, r.URL.Path)
	}
	if d.State != "observe" {
		ev.Bait = decoy.Bait(r.URL.Path)
	}
	if d.Writes > 0 {
		ev.Verb, ev.WriteStep = method, d.Writes
		ev.Mutation = mutation(r.URL.Path)
	}
	play := method == "GET" && s.Games.Enabled && s.Engine.Mode == "decoy"
	if s.Fiction != nil && !play {
		ev.Fiction = s.Fiction(d)
	}
	var response decoy.Response
	if play {
		w.Header().Set("Referrer-Policy", "no-referrer")
		in := games.Input{Path: r.URL.Path, Agent: r.UserAgent(), Route: d.Route, Profile: s.Profile, Canary: strings.Contains(d.Source, "_vault_")}
		if len(r.URL.RawQuery) <= 256 {
			in.Answer = r.URL.Query().Get("answer")
		}
		response = s.render(key, &ev, in)
	} else {
		response = s.render(key, &ev)
	}
	if ev.Head {
		response.Body = ""
	}
	ev.BodyHash = engine.Hash(key, response.Body)
	ev.BodySize = len(response.Body)
	if response.Code == 429 {
		w.Header().Set("Retry-After", "15")
	}
	if d.ID[0]&1 == 1 {
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	s.deliver(rw, r, &ev, response)
	if method == "GET" && rw.code == 200 {
		s.Engine.RememberAccess(d.ID, decoy.IssuedAccess(response.Body))
	}
}

func (s *Shield) render(key []byte, ev *report.Event, game ...games.Input) decoy.Response {
	if s.renderSlots != nil && ev.Mutation == "" {
		select {
		case s.renderSlots <- struct{}{}:
			defer func() { <-s.renderSlots }()
		default:
			s.limits.mu.Lock()
			s.limits.shed++
			s.limits.mu.Unlock()
			ev.Busy = true
		}
	}
	if len(game) > 0 && !ev.Busy {
		ev.Game = &games.Frame{Outcome: "maintenance", Stop: "capacity"}
		var response decoy.Response
		if s.Engine.WithGame(ev.Decision, func(state *games.State) {
			state.Play(s.Games, time.Now(), game[0], func(n int) string { return decoy.GameSeed(key, ev.ID, n) }, func(f *games.Frame) string {
				ev.Game = f
				response = decoy.Render(key, ev.View)
				return response.Body
			})
		}) {
			return response
		}
	}
	return decoy.Render(key, ev.View)
}

func mutation(path string) string {
	p := strings.ToLower(path)
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "reset", "password-reset", "reset-password", "forgot-password", "forgot":
			return "reset"
		case "checkout", "payment", "payments", "pay":
			return "checkout"
		}
	}
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "auth", "login", "signin", "signup", "register", "session", "sessions", "token", "oauth", "admin":
			return "auth"
		}
	}
	if strings.HasPrefix(p, "/api/") || p == "/api" {
		return "api"
	}
	return "other"
}
