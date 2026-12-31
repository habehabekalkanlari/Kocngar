// Package originpolicy applies additional restrictions before origin forwarding.
package originpolicy

import (
	"crypto/sha256"
	"errors"
	"log"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

type Config struct {
	Enabled        bool   `yaml:"enabled"`
	APIPerMinute   int    `yaml:"api_per_minute"`
	ChallengeScore int    `yaml:"challenge_score"`
	PrivatePrefix  string `yaml:"private_prefix"`
}

const maxClients = 16384

type Policy struct {
	cfg      Config
	mu       sync.Mutex
	window   time.Time
	counts   map[[32]byte]int
	overflow bool
}

func New(cfg Config) (*Policy, error) {
	if cfg.APIPerMinute == 0 {
		cfg.APIPerMinute = 120
	}
	if cfg.ChallengeScore == 0 {
		cfg.ChallengeScore = 25
	}
	if cfg.APIPerMinute < 1 || cfg.ChallengeScore < 1 || cfg.ChallengeScore > 100 {
		return nil, errors.New("origin policy requires a positive API quota and challenge score in 1..100")
	}
	if cfg.PrivatePrefix == "" {
		cfg.PrivatePrefix = "/private"
	}
	prefix, ok := canonical(cfg.PrivatePrefix)
	if !ok {
		return nil, errors.New("origin policy requires a canonical absolute private prefix")
	}
	cfg.PrivatePrefix = prefix
	return &Policy{cfg: cfg, counts: make(map[[32]byte]int)}, nil
}

// Input is URL.Path, already decoded once. Reject ambiguous routing rather
// than checking one interpretation and forwarding another to the origin.
func canonical(s string) (string, bool) {
	if !strings.HasPrefix(s, "/") || strings.ContainsAny(s, `%\;?#`) {
		return "", false
	}
	for _, r := range s {
		if r <= ' ' || r == 127 {
			return "", false
		}
	}
	if s != "/" {
		s = strings.TrimSuffix(s, "/")
		if s == "/" || path.Clean(s) != s || strings.HasSuffix(s, ".") || strings.Contains(s, "./") {
			return "", false
		}
	}
	return strings.ToLower(s), true
}

func under(s, prefix string) bool {
	return prefix == "/" || s == prefix || strings.HasPrefix(s, prefix+"/")
}

// Check returns zero to continue to normal application authorization.
func (p *Policy) Check(d engine.Decision, requestPath string, authorized bool, now time.Time) (int, string) {
	if p == nil || !p.cfg.Enabled {
		return 0, ""
	}
	s, ok := canonical(requestPath)
	if !ok {
		return http.StatusForbidden, "ambiguous_path"
	}
	if under(s, p.cfg.PrivatePrefix) && !authorized {
		return http.StatusForbidden, "private_authorization_required"
	}
	if under(s, "/api") && !p.allow(d.ID, now) {
		return http.StatusTooManyRequests, "api_quota"
	}
	if d.Score >= p.cfg.ChallengeScore && accountPath(s) && corroborated(d) {
		return http.StatusForbidden, "risk_challenge"
	}
	return 0, ""
}

func accountPath(s string) bool {
	for _, prefix := range []string{"/account", "/accounts", "/admin", "/login", "/signup", "/register", "/reset", "/wp-admin"} {
		if under(s, prefix) || under(s, "/api"+prefix) {
			return true
		}
	}
	return false
}

// Correlated labels from the same behavior count only once.
func corroborated(d engine.Decision) bool {
	var first int
	for _, signals := range [][]string{d.Evidence, d.Signals} {
		for _, signal := range signals {
			var family int
			switch signal {
			case "auth_failures", "auth_sequence", "account_burst":
				family = 1
			case "walking", "breadth", "recon":
				family = 2
			case "iteration", "mutation", "dead_end_revisit":
				family = 3
			case "canary", "cross_campaign_reuse", "credential_reuse_fast":
				family = 4
			case "ssrf_probe":
				family = 5
			default:
				continue
			}
			if first != 0 && first != family {
				return true
			}
			first = family
		}
	}
	return false
}

func (p *Policy) allow(id string, now time.Time) bool {
	key := sha256.Sum256([]byte(id))
	minute := now.UTC().Truncate(time.Minute)
	p.mu.Lock()
	defer p.mu.Unlock()
	if minute.After(p.window) {
		clear(p.counts)
		p.overflow = false
		p.window = minute
	}
	n, seen := p.counts[key]
	if !seen && len(p.counts) >= maxClients {
		if !p.overflow {
			log.Print("API quota table full; new clients retain behavioral checks only")
			p.overflow = true
		}
		return true
	}
	if n >= p.cfg.APIPerMinute {
		return false
	}
	p.counts[key] = n + 1
	return true
}
