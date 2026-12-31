package engine

import (
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Only local classification. Never resolve, connect to, or retain a supplied URL.
func internalTarget(raw string) bool {
	if len(raw) > 4096 {
		return false
	}
	for _, part := range strings.Split(raw, "&") {
		k, v, _ := strings.Cut(part, "=")
		switch strings.ToLower(k) {
		case "url", "uri", "target", "callback", "webhook", "fetch", "endpoint", "redirect_uri":
		default:
			continue
		}
		for range 2 {
			next, err := url.QueryUnescape(v)
			if err != nil || next == v {
				break
			}
			v = next
		}
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" {
			continue
		}
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		if host == "localhost" || host == "metadata.google.internal" || strings.HasSuffix(host, ".localhost") {
			return true
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			n, err := strconv.ParseUint(host, 0, 32)
			if err != nil {
				continue
			}
			ip = netip.AddrFrom4([4]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)})
		}
		ip = ip.Unmap()
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.String() == "100.100.100.200" {
			return true
		}
	}
	return false
}

type behavior struct {
	access                                       string
	last, signup, probe, failed, issued          time.Time
	lastPath, lastQuery, failedPath, failedQuery string
	rapid, bursts, signups                       int
	named                                        bool
}

func (b *behavior) track(r *http.Request, path, route, ph, qh string, prior int, source, id string, now time.Time, add func(string)) {
	if !b.named && contains(strings.ToLower(r.UserAgent()), []string{"artex", "cairn", "pentagi", "hexstrike", "cyberstrikeai", "cyber strike ai"}) {
		add("framework_name")
		b.named = true
	}
	if internalTarget(r.URL.RawQuery) && now.Sub(b.probe) > 30*time.Second {
		add("ssrf_probe")
		b.probe = now
	}
	if r.Method == "POST" && feature(path) == "signup" {
		if now.Sub(b.signup) > 10*time.Second {
			b.signups = 0
			b.signup = now
		}
		b.signups++
		if b.signups == 3 {
			add("account_burst")
		}
	}
	if prior >= 400 && prior < 500 && b.lastPath != "" && b.failed.IsZero() {
		b.failed, b.failedPath, b.failedQuery = b.last, b.lastPath, b.lastQuery
	}
	if age := now.Sub(b.failed); age > time.Hour {
		b.failed = time.Time{}
	} else if age >= time.Minute && ph == b.failedPath && qh != b.failedQuery {
		add("dead_end_revisit")
		b.failed = time.Time{}
	}
	if r.Method == "POST" && feature(path) == "login" && source == b.access && strings.HasPrefix(source, id+"_") && now.Sub(b.issued) <= 30*time.Second {
		add("credential_reuse_fast")
	}
	// A pause followed by repeated rapid denials is weak evidence only.
	gap := now.Sub(b.last)
	if gap >= 2*time.Second {
		if gap > 15*time.Second {
			b.bursts = 0
		}
		b.rapid = 0
	} else if prior >= 400 && prior < 500 && (route == "api" || route == "admin") {
		b.rapid++
		if b.rapid == 4 {
			b.bursts++
			if b.bursts == 2 {
				add("think_burst_cadence")
			}
		}
	} else {
		b.rapid = 0
	}
	b.last, b.lastPath, b.lastQuery = now, ph, qh
}

// RememberAccess stores just the signed marker's synthetic payload, never
// submitted credentials. Only completed GETs can seed fast reuse evidence.
func (e *Engine) RememberAccess(id, payload string) {
	if payload == "" || !strings.HasPrefix(payload, id+"_") {
		return
	}
	if c := e.byID(id); c != nil {
		c.mu.Lock()
		c.behavior.issued, c.behavior.access = time.Now(), payload
		c.mu.Unlock()
	}
}
