package llm

import (
	"context"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

const maxCampaigns = 2048

type Status struct {
	Enabled                  bool
	Provider, Model, State   string
	SpendUSD, DailyBudgetUSD float64
	Calls                    int64
}
type campaign struct {
	last      time.Time
	history   []engine.Decision
	tried     map[string]bool
	facts     map[string]Facts
	summary   string
	predicted bool
}
type task struct {
	id, theme string
	campaign  *campaign
	preview   bool
}
type Brain struct {
	mu                sync.Mutex
	cfg               Config
	key, disabledPath string
	ledger            *ledger
	client            *transport
	cache             map[string]*campaign
	work              chan task
	ctx               context.Context
	cancel            context.CancelFunc
	workers           sync.WaitGroup
	state, warned     string
	cooldown, sweep   time.Time
	warning           func()
}

func New(dir string, cfg Config, warning func()) *Brain {
	ctx, cancel := context.WithCancel(context.Background())
	b := &Brain{cfg: cfg, warning: warning, ctx: ctx, cancel: cancel, state: "off", disabledPath: filepath.Join(dir, "llm.disabled")}
	if !cfg.Enabled {
		return b
	}
	if _, err := os.Stat(b.disabledPath); !os.IsNotExist(err) {
		b.state = "disabled by owner"
		return b
	}
	key := strings.TrimSpace(os.Getenv(cfg.APIKeyEnv))
	if key == "" {
		b.state = "no key"
		return b
	}
	b.state = "invalid settings"
	for _, v := range []float64{cfg.DailyBudgetUSD, cfg.CampaignBudgetUSD, cfg.InputUSDPerMillion, cfg.OutputUSDPerMillion} {
		if v <= 0 || v > 100000 || math.IsNaN(v) || math.IsInf(v, 0) {
			return b
		}
	}
	if cfg.TimeoutSeconds < 1 || cfg.TimeoutSeconds > 60 || cfg.MaxTokensPerCall < 1 || cfg.MaxTokensPerCall > 4096 ||
		cfg.Model == "" || len(cfg.Model) > 128 || strings.Contains(cfg.Model, key) || strings.Contains(cfg.Provider, key) || strings.Contains(cfg.BaseURL, key) {
		return b
	}
	client, err := newTransport(cfg, key)
	if err != nil {
		return b
	}
	ledger, err := newLedger(dir, cfg)
	if err != nil {
		b.state = "budget unavailable"
		return b
	}
	b.key, b.client, b.ledger = key, client, ledger
	b.state = "ready"
	b.cache = make(map[string]*campaign)
	b.work = make(chan task, 64)
	for range 2 {
		b.workers.Add(1)
		go b.worker()
	}
	return b
}
func (b *Brain) Close() { b.cancel(); b.workers.Wait() }
func (b *Brain) Disable() error {
	b.cancel()
	b.mu.Lock()
	b.state = "disabled by owner"
	b.cache = nil
	b.mu.Unlock()
	return os.WriteFile(b.disabledPath, []byte("Remove this file and restart to enable configured generation.\n"), 0600)
}
func (b *Brain) Status() Status {
	b.mu.Lock()
	s := Status{State: b.state, DailyBudgetUSD: b.cfg.DailyBudgetUSD, Enabled: b.client != nil && b.ctx.Err() == nil}
	if b.client != nil {
		s.Provider = b.cfg.Provider
		s.Model = b.cfg.Model
	}
	b.mu.Unlock()
	if b.ledger != nil {
		s.SpendUSD, s.Calls = b.ledger.snapshot()
	}
	return s
}
func (b *Brain) Summary(id string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c := b.cache[id]; c != nil {
		return c.summary
	}
	return ""
}

// Fiction never performs network or disk I/O. A cache miss immediately gives
// the caller the normal template. Only already-diverted requests enter here.
func (b *Brain) Fiction(d engine.Decision) string {
	if b.client == nil || d.Step == 0 || d.ID == "" || d.State != "decoy" && d.State != "burn" {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ctx.Err() != nil {
		return ""
	}
	now := time.Now()
	if now.After(b.sweep) {
		for id, c := range b.cache {
			if now.Sub(c.last) > 15*time.Minute {
				delete(b.cache, id)
			}
		}
		b.sweep = now.Add(time.Minute)
	}
	c := b.cache[d.ID]
	if c == nil {
		if len(b.cache) >= maxCampaigns {
			return ""
		}
		c = &campaign{facts: map[string]Facts{}, tried: map[string]bool{}}
		b.cache[d.ID] = c
	}
	c.last = now
	theme := d.Route
	if (theme == "other" || theme == "docs") && d.Affinity != "" {
		theme = d.Affinity
	}
	theme = safeTheme(theme)
	// Keep only bounded decision categories; the prompt applies a second allowlist.
	c.history = append(c.history, engine.Decision{Route: theme, Signals: append([]string(nil), d.Signals...), State: d.State, Step: d.Step})
	if len(c.history) > 12 {
		c.history = c.history[1:]
	}
	if f, ok := c.facts[theme]; ok {
		return f.Fiction
	}
	if !c.tried[theme] && !now.Before(b.cooldown) {
		select {
		case b.work <- task{d.ID, theme, c, false}:
			c.tried[theme] = true
		default:
		}
	}
	return ""
}
func (b *Brain) worker() {
	defer b.workers.Done()
	for {
		select {
		case <-b.ctx.Done():
			return
		case job := <-b.work:
			b.generate(job)
		}
	}
}
func (b *Brain) pause(reason string, until time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ctx.Err() != nil {
		return
	}
	if b.state != reason {
		log.Printf("LLM: %s; using offline templates", reason)
	}
	b.cooldown = until
	b.state = reason
}
func (b *Brain) checkWarning() {
	spend, _ := b.ledger.snapshot()
	if spend < 0.8*b.cfg.DailyBudgetUSD {
		return
	}
	day := time.Now().UTC().Format(time.DateOnly)
	b.mu.Lock()
	if b.warned == day {
		b.mu.Unlock()
		return
	}
	b.warned = day
	b.mu.Unlock()
	log.Print("LLM: daily spending at or above 80% of budget")
	if b.warning != nil {
		b.warning()
	}
}
func (b *Brain) generate(job task) {
	b.mu.Lock()
	c := b.cache[job.id]
	if c != job.campaign || b.ctx.Err() != nil || time.Now().Before(b.cooldown) {
		b.mu.Unlock()
		return
	}
	history := append([]engine.Decision(nil), c.history...)
	b.mu.Unlock()
	text := prompt(history, job.theme)
	ctx, cancel := context.WithTimeout(b.ctx, time.Duration(b.cfg.TimeoutSeconds)*time.Second)
	defer cancel()
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return
		}
		// One token per UTF-8 byte plus room for provider framing. Every retry
		// needs its own durable reservation, even after an ambiguous timeout.
		ticket, err := b.ledger.reserve(job.id, int64(len(text)+1024))
		if err != nil {
			switch {
			case errors.Is(err, errCampaignCap):
				b.mu.Lock()
				if !c.tried["budget"] {
					log.Print("LLM: campaign cap reached; using offline templates")
					c.tried["budget"] = true
				}
				b.mu.Unlock()
			case errors.Is(err, errDailyCap):
				b.pause("daily cap reached", time.Now().UTC().Truncate(24*time.Hour).Add(24*time.Hour))
			default:
				b.pause("budget unavailable", time.Now().Add(time.Minute))
			}
			return
		}
		raw, usage, callErr := b.client.call(ctx, text)
		if usage.Input > 0 && usage.Output > 0 {
			if err := b.ledger.settle(ticket, usage); err != nil {
				b.pause("usage outside budget bounds", time.Now().Add(24*time.Hour))
				return
			}
		}
		b.checkWarning()
		if callErr != nil {
			if attempt == 0 && ctx.Err() == nil && errors.Is(callErr, errRequest) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(250 * time.Millisecond):
					continue
				}
			}
			b.pause("provider unavailable", time.Now().Add(time.Minute))
			return
		}
		facts, err := parseFacts(raw, b.key)
		if err != nil {
			b.pause("invalid response", time.Now().Add(time.Minute))
			return
		}
		b.mu.Lock()
		if b.cache[job.id] == c && b.ctx.Err() == nil {
			c.facts[job.theme] = facts
			if !job.preview {
				c.summary = facts.Summary
			}
			if !time.Now().Before(b.cooldown) {
				b.state = "ready"
			}
			// Only one speculative generation per campaign. Predictions never route
			// requests, influence weights, or spawn another prediction chain.
			next := predictedTheme(facts.Next)
			if !job.preview && !c.predicted && next != "" && next != "other" && !c.tried[next] {
				select {
				case b.work <- task{job.id, next, c, true}:
					c.tried[next] = true
					c.predicted = true
				default:
				}
			}
		}
		b.mu.Unlock()
		return
	}
}
