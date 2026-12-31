package proxy

import (
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/report"
)

type tarpitLimits struct {
	mu                    sync.Mutex
	campaigns             map[string]*campaignWait
	sweep                 time.Time
	shed, delayed, waitMS int64
}

type campaignWait struct {
	active  int
	used    time.Duration // includes outstanding reservations
	history []waitCharge
}

type waitCharge struct {
	until time.Time
	wait  time.Duration
}

func (s *Shield) TarpitStats() any {
	l := &s.limits
	l.mu.Lock()
	defer l.mu.Unlock()
	return map[string]any{
		"occupied": len(s.Slots), "capacity": cap(s.Slots),
		"shed": l.shed, "delayed": l.delayed, "wait_ms": l.waitMS,
	}
}

func (l *tarpitLimits) cleanup(now time.Time) {
	if now.Before(l.sweep) {
		return
	}
	l.sweep = now.Add(time.Minute)
	for id, c := range l.campaigns {
		if c.active == 0 && (len(c.history) == 0 || !now.Before(c.history[len(c.history)-1].until)) {
			delete(l.campaigns, id)
		}
	}
}

// Reserve before sleeping. Never queue for a slot or evict live accounting
// to make room for a new session.
func (s *Shield) reserveWait(id string, delay time.Duration, stream bool) (time.Duration, bool) {
	l := &s.limits
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.cleanup(now)
	if l.campaigns == nil {
		l.campaigns = make(map[string]*campaignWait)
	}
	c := l.campaigns[id]
	if c == nil {
		if len(l.campaigns) >= 8192 {
			l.shed++
			return 0, false
		}
		c = &campaignWait{}
	}
	for len(c.history) > 0 && !now.Before(c.history[0].until) {
		c.used -= c.history[0].wait
		c.history = c.history[1:]
	}
	budget := s.CampaignWait
	if budget == 0 {
		budget = 30 * time.Second
	}
	if c.active >= 2 || len(c.history)+c.active >= 128 || c.used >= budget {
		l.shed++
		return 0, false
	}
	delay = min(delay, budget-c.used)
	select {
	case s.Slots <- struct{}{}:
	default:
		l.shed++
		return 0, false
	}
	// Under pressure keep the response intact but skip incremental flushes.
	if stream && (len(s.Slots)-1)*4 >= cap(s.Slots)*3 {
		stream = false
		l.shed++
	}
	l.campaigns[id] = c
	c.active++
	c.used += delay
	l.delayed++
	return delay, stream
}

func (s *Shield) finishWait(id string, reserved, waited time.Duration) {
	l := &s.limits
	l.mu.Lock()
	defer l.mu.Unlock()
	<-s.Slots
	c := l.campaigns[id]
	c.active--
	// Charge from completion so no in-flight wait ages out prematurely.
	charged := min(reserved, waited)
	c.used -= reserved - charged
	if charged > 0 {
		c.history = append(c.history, waitCharge{time.Now().Add(time.Minute), charged})
	}
	l.waitMS += waited.Milliseconds()
}

func (s *Shield) deliver(w *recorder, r *http.Request, ev *report.Event, response decoy.Response) {
	ctx := r.Context()
	if ctx.Err() != nil {
		w.code = 499
		return
	}
	w.Header().Set("Content-Type", response.Type)
	head := ev.Head || r.Method == http.MethodHead
	start := time.Now()
	maxWait := min(max(s.Max, 0), 30*time.Second)
	// Bound blocked writes as well as intentional waits, allowing one second
	// for delivery. Respect an earlier caller deadline.
	deadline := start.Add(maxWait + time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(deadline)

	var delay, waited time.Duration
	var stream bool
	// Step counts diversions for this session, not ordinary requests.
	if !ev.Busy && maxWait > 0 && ev.ID != "" && ev.Step >= 2 && (ev.State == "burn" || ev.State == "decoy") {
		threshold := 0
		if s.Engine != nil {
			threshold = s.Engine.Limits.Decoy
		}
		if ev.Score >= threshold {
			delay = min(maxWait, time.Duration(ev.Score-threshold+1)*time.Duration(min(ev.Step, 10))*20*time.Millisecond)
			delay -= rand.N(min(delay/10, 25*time.Millisecond) + 1)
			stream = !head && ev.State == "burn" && response.Code == 200 && len(response.Body) > 1024
			delay, stream = s.reserveWait(ev.ID, delay, stream)
			if delay > 0 {
				defer func() {
					ev.WaitMS = waited.Milliseconds()
					s.finishWait(ev.ID, delay, waited)
				}()
			}
		}
	}
	parts := 1
	if stream {
		parts = 4
	}
	for i := 1; i <= parts; i++ {
		// Absolute targets prevent slow writes from extending the delay.
		target := start.Add(delay * time.Duration(i) / time.Duration(parts))
		if deadline.Before(target) {
			target = deadline
		}
		if remaining := time.Until(target); remaining > 0 {
			before := time.Now()
			timer := time.NewTimer(remaining)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
			waited += time.Since(before)
		}
		if ctx.Err() != nil || !time.Now().Before(deadline) {
			w.code = 499
			return
		}
		if i == 1 {
			w.WriteHeader(response.Code)
		}
		if head {
			return
		}
		body := response.Body[(i-1)*len(response.Body)/parts : i*len(response.Body)/parts]
		if _, err := io.WriteString(w, body); err != nil {
			w.code = 499
			return
		}
		if stream {
			if err := controller.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
				w.code = 499
				return
			}
		}
	}
}
