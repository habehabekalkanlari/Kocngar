// Package edge sends short-lived diversion feedback to one configured receiver.
package edge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/outbound"
)

type Config struct {
	Enabled    bool   `yaml:"enabled"`
	Webhook    string `yaml:"webhook"`
	TokenEnv   string `yaml:"token_env"`
	TTLSeconds int    `yaml:"ttl_seconds"`
	QueueSize  int    `yaml:"queue_size"`
}

type Event struct {
	Campaign string `json:"campaign_id"`
	Category string `json:"path_category"`
	ASN      uint32 `json:"asn,omitempty"`
	JA4      string `json:"ja4,omitempty"`
	Expires  int64  `json:"expires_at"`
}

var (
	idPattern    = regexp.MustCompile(`^[0-9a-f]{24}$`)
	ja4Pattern   = regexp.MustCompile(`^[tqd](13|12|11|10|s3|s2|d1|d2|d3|00)[di][0-9]{4}[a-zA-Z0-9]{2}_[0-9a-f]{12}_[0-9a-f]{12}$`)
	tokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/-]{32,512}={0,2}$`)
)

func (v Event) Valid(now time.Time) bool {
	switch v.Category {
	case "staging", "approval", "history", "manifest", "repo", "backup", "admin", "docs", "api", "archive", "other":
	default:
		return false
	}
	return idPattern.MatchString(v.Campaign) && (v.JA4 == "" || ja4Pattern.MatchString(v.JA4)) &&
		v.Expires > now.Unix() && v.Expires <= now.Unix()+300
}

type Edge struct {
	queue                 chan Event
	cancel                context.CancelFunc
	done                  chan struct{}
	ttl                   time.Duration
	sent, failed, dropped atomic.Uint64
}

func New(c Config) (*Edge, error) {
	tr := outbound.Transport(true)
	tr.MaxResponseHeaderBytes = 16384
	return newSender(c, tr)
}

func newSender(c Config, transport http.RoundTripper) (*Edge, error) {
	if !c.Enabled {
		return &Edge{}, nil
	}
	if c.TTLSeconds == 0 {
		c.TTLSeconds = 60
	}
	if c.QueueSize == 0 {
		c.QueueSize = 128
	}
	if c.TokenEnv == "" {
		c.TokenEnv = "ARTEXFIGHT_EDGE_TOKEN"
	}
	if c.TTLSeconds < 1 || c.TTLSeconds > 300 || c.QueueSize < 1 || c.QueueSize > 4096 {
		return nil, errors.New("edge: ttl_seconds must be 1..300 and queue_size 1..4096")
	}
	u, err := url.Parse(c.Webhook)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(c.Webhook, "?#") {
		return nil, errors.New("edge: expected fixed HTTPS webhook without credentials, query or fragment")
	}
	token := os.Getenv(c.TokenEnv)
	if !tokenPattern.MatchString(token) {
		return nil, errors.New("edge: missing or invalid bearer token")
	}
	client := &http.Client{
		Transport:     transport,
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &Edge{queue: make(chan Event, c.QueueSize), cancel: cancel, done: make(chan struct{}), ttl: time.Duration(c.TTLSeconds) * time.Second}
	go e.run(ctx, client, c.Webhook, token)
	return e, nil
}

func (e *Edge) Observe(r *http.Request, d engine.Decision, trusted bool) {
	if e.queue == nil {
		return
	}
	now := time.Now()
	v := Event{Campaign: d.ID, Category: d.Route, Expires: now.Add(e.ttl).Unix()}
	if trusted {
		if a := r.Header.Values("AF-Edge-ASN"); len(a) == 1 && len(a[0]) <= 10 && !strings.HasPrefix(a[0], "0") {
			if n, err := strconv.ParseUint(a[0], 10, 32); err == nil {
				v.ASN = uint32(n)
			}
		}
		if j := r.Header.Values("AF-Edge-JA4"); len(j) == 1 && ja4Pattern.MatchString(j[0]) {
			v.JA4 = strings.Clone(j[0])
		}
	}
	if !v.Valid(now) {
		e.dropped.Add(1)
		return
	}
	select {
	case e.queue <- v:
	default:
		e.dropped.Add(1)
	}
}

func (e *Edge) run(ctx context.Context, client *http.Client, endpoint, token string) {
	defer close(e.done)
	defer client.CloseIdleConnections()
	for {
		select {
		case <-ctx.Done():
			return
		case v := <-e.queue:
			if v.Expires <= time.Now().Unix() {
				e.dropped.Add(1)
				continue
			}
			body, _ := json.Marshal(v)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
			if err != nil {
				e.failed.Add(1)
				continue
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			res, err := client.Do(req)
			if err == nil {
				res.Body.Close()
			}
			if err != nil || res.StatusCode/100 != 2 {
				e.failed.Add(1)
			} else {
				e.sent.Add(1)
			}
		}
	}
}

func (e *Edge) Close() {
	if e.cancel != nil {
		e.cancel()
		<-e.done
	}
}

func (e *Edge) Stats() any {
	return map[string]any{"enabled": e.queue != nil, "queued": len(e.queue), "sent": e.sent.Load(), "failed": e.failed.Load(), "dropped": e.dropped.Load()}
}
