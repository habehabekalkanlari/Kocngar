package proxy

import (
	"bytes"
	"crypto/hmac"
	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/report"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Shield struct {
	Engine  *engine.Engine
	Allow   []netip.Prefix
	Trusted []netip.Prefix
	Add     func(report.Event)
	Max     time.Duration
	Owner   string
	Origin  http.Handler
	Slots   chan struct{}
}

func New(target *url.URL, e *engine.Engine) *Shield {
	tr := http.DefaultTransport.(*http.Transport).Clone()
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
	return &Shield{Engine: e, Origin: rp, Slots: make(chan struct{}, 128)}
}

type recorder struct {
	http.ResponseWriter
	code      int
	committed bool
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *recorder) WriteHeader(code int) {
	if w.committed {
		return
	}
	if code >= 200 || code == 101 {
		w.code = code
		w.committed = true
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *recorder) Write(b []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}

// Recover before any response or upstream side effect. Never retry a write.
func (s *Shield) decide(r *http.Request) (d engine.Decision) {
	defer func() {
		if recover() != nil {
			log.Print("risk engine unavailable; passing through")
			d = engine.Decision{State: "observe"}
		}
	}()
	text := r.URL.RequestURI() + " " + r.Header.Get("Authorization") + " " + r.Header.Get("X-Api-Key")
	if r.Body != nil && r.ContentLength > 0 && r.ContentLength <= 8192 && r.Header.Get("Expect") == "" {
		body, err := io.ReadAll(io.LimitReader(r.Body, 8192))
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), r.Body), r.Body}
		if err == nil {
			text += " " + string(body)
		}
	}
	return s.Engine.Decide(r, decoy.Source(s.Engine.Key, text))
}
func (s *Shield) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if engine.Matches(engine.IP(r), s.Trusted) {
		if a, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil {
			r.RemoteAddr = net.JoinHostPort(a.String(), "0")
		} else {
			http.Error(w, "missing client address", 400)
			return
		}
	} else {
		r.Header.Del("X-Forwarded-Proto")
	}
	s.handle(w, r, s.Origin)
}

// Middleware is a local-only decision endpoint. It has no origin access.
func (s *Shield) Middleware(w http.ResponseWriter, r *http.Request) {
	ip, err := netip.ParseAddr(r.Header.Get("X-AF-Peer"))
	if err != nil {
		http.Error(w, "invalid peer", 400)
		return
	}
	r.RemoteAddr = netip.AddrPortFrom(ip, 0).String()
	s.handle(w, r, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
}
func (s *Shield) handle(w http.ResponseWriter, r *http.Request, pass http.Handler) {
	key := s.Engine.Key
	if r.URL.Path == "/.well-known/af-owner" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
		if s.Owner != "" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<!doctype html><title>Owner access</title><form method="post"><label>Owner key <input type="password" name="key" required></label><button>This was me</button></form>`)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if s.Owner == "" || r.Method != "POST" || !hmac.Equal([]byte(r.PostFormValue("key")), []byte(s.Owner)) {
			http.NotFound(w, r)
			return
		}
		expires := strconv.FormatInt(time.Now().Unix()+900, 10)
		http.SetCookie(w, &http.Cookie{Name: "af_owner", Value: expires + "." + engine.Hash(key, "owner:"+expires), Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: 900})
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/", 303)
		return
	}
	bypass := engine.Matches(engine.IP(r), s.Allow)
	if c, err := r.Cookie("af_owner"); err == nil && s.Owner != "" {
		exp, mac, _ := strings.Cut(c.Value, ".")
		until, _ := strconv.ParseInt(exp, 10, 64)
		bypass = bypass || until > time.Now().Unix() && hmac.Equal([]byte(mac), []byte(engine.Hash(key, "owner:"+exp)))
	}
	var kept []string
	strip := false
	for _, line := range r.Header.Values("Cookie") {
		for _, pair := range strings.Split(line, ";") {
			pair = strings.TrimSpace(pair)
			if !strings.HasPrefix(pair, "af_owner=") && !strings.HasPrefix(pair, "af_session=") {
				kept = append(kept, pair)
			} else {
				strip = true
			}
		}
	}
	d := engine.Decision{State: "observe", Route: "allowlisted"}
	if !bypass {
		d = s.decide(r)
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
	ev := report.Event{View: decoy.View{Decision: d, Page: page, Post: method == "POST", Head: method == "HEAD"}, Method: method, At: time.Now().UTC(), PathHash: engine.Hash(key, r.URL.Path)}
	rw := &recorder{ResponseWriter: w, code: 200}
	defer func() {
		ev.Status = rw.code
		s.Engine.Feedback(d.ID, rw.code)
		if s.Add != nil {
			s.Add(ev)
		}
	}()
	if d.Score > 0 && s.Engine.Mode != "observe" {
		w.Header().Set("Cache-Control", "private, no-store")
		http.SetCookie(w, &http.Cookie{Name: "af_session", Value: d.ID + "." + engine.Hash(key, "session:"+d.ID), Path: "/", MaxAge: 900, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	}
	if d.State == "observe" {
		pass.ServeHTTP(rw, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if d.State == "challenge" {
		w.Header().Set("Retry-After", "30")
		http.Error(rw, "Request paused. Please retry later.", 429)
		return
	}
	response := decoy.Render(key, ev.View)
	if ev.Head {
		response.Body = ""
	}
	ev.BodyHash = engine.Hash(key, response.Body)
	if response.Code == 429 {
		w.Header().Set("Retry-After", "15")
	}
	w.Header().Set("Content-Type", response.Type)
	if s.Max > 0 {
		select {
		case s.Slots <- struct{}{}:
			defer func() { <-s.Slots }()
			delay := min(s.Max, time.Duration(d.Score-s.Engine.Limits.Decoy+1)*time.Duration(min(d.Step, 10))*20*time.Millisecond)
			// Stream at most four pieces within the same total time budget.
			if d.State == "burn" && len(response.Body) > 1024 && response.Code == 200 {
				rw.WriteHeader(response.Code)
				for i := 0; i < 4; i++ {
					start := time.Now()
					select {
					case <-r.Context().Done():
						ev.WaitMS += time.Since(start).Milliseconds()
						rw.code = 499
						return
					case <-time.After(delay / 4):
						ev.WaitMS += time.Since(start).Milliseconds()
					}
					if _, err := io.WriteString(rw, response.Body[i*len(response.Body)/4:(i+1)*len(response.Body)/4]); err != nil {
						rw.code = 499
						return
					}
					if err := http.NewResponseController(rw).Flush(); err != nil {
						rw.code = 499
						return
					}
				}
				return
			}
			start := time.Now()
			select {
			case <-r.Context().Done():
				ev.WaitMS = time.Since(start).Milliseconds()
				rw.code = 499
				return
			case <-time.After(delay):
				ev.WaitMS = time.Since(start).Milliseconds()
			}
		default:
		}
	}
	rw.WriteHeader(response.Code)
	if !ev.Head {
		if _, err := io.WriteString(rw, response.Body); err != nil {
			rw.code = 499
		}
	}
}
