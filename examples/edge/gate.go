// Package edgeexample is a local, single-site challenge gate.
package edgeexample

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/saenel/ArtexFight/internal/edge"
	"github.com/saenel/ArtexFight/internal/engine"
)

type key struct {
	category string
	asn      uint32
	ja4      string
}

type Gate struct {
	mu              sync.Mutex
	until           map[key]int64
	token, password string
}

func New(token, password string) *Gate {
	return &Gate{until: make(map[key]int64), token: token, password: password}
}

// Receive belongs on a separate, private HTTPS listener.
func (g *Gate) Receive(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Values("Authorization")
	if g.token == "" || len(auth) != 1 || subtle.ConstantTimeCompare([]byte(auth[0]), []byte("Bearer "+g.token)) != 1 {
		w.WriteHeader(401)
		return
	}
	if r.Method != "POST" || r.URL.RequestURI() != "/feedback" || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(400)
		return
	}
	var v edge.Event
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&v) != nil || dec.Decode(new(any)) != io.EOF || !v.Valid(time.Now()) {
		w.WriteHeader(400)
		return
	}
	if v.ASN != 0 && v.JA4 != "" && !g.install(key{v.Category, v.ASN, v.JA4}, v.Expires) {
		w.WriteHeader(503)
		return
	}
	w.WriteHeader(204)
}

func (g *Gate) install(k key, expires int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.until) >= 1024 && g.until[k] == 0 {
		now := time.Now().Unix()
		for old, t := range g.until {
			if t <= now {
				delete(g.until, old)
			}
		}
		if len(g.until) >= 1024 {
			return false
		}
	}
	g.until[k] = max(g.until[k], expires)
	return true
}

// Wrap is for a dedicated demo origin without application Authorization.
// Metadata must come from the terminating edge, never public headers.
func (g *Gate) Wrap(next http.Handler, metadata func(*http.Request) (uint32, string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asn, ja4 := metadata(r)
		k := key{engine.Route(strings.ToLower(r.URL.Path)), asn, ja4}
		g.mu.Lock()
		active := g.until[k] > time.Now().Unix()
		g.mu.Unlock()
		user, pass, ok := r.BasicAuth()
		r.Header.Del("Authorization")
		r.Header.Del("AF-Edge-ASN")
		r.Header.Del("AF-Edge-JA4")
		w.Header().Set("Cache-Control", "private, no-store")
		if active && (!ok || user != "demo" || g.password == "" || subtle.ConstantTimeCompare([]byte(pass), []byte(g.password)) != 1) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Local challenge"`)
			w.WriteHeader(401)
			return
		}
		next.ServeHTTP(w, r)
	})
}
