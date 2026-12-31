package llm

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	errDailyCap    = errors.New("daily LLM budget exceeded")
	errCampaignCap = errors.New("campaign LLM budget exceeded")
)

const (
	ledgerName = "llm-budget.json"
	nanoUSD    = 1_000_000_000
	retention  = 48 * time.Hour
)

type campaignSpend struct {
	Start, Last time.Time
	Spent       int64
}

type budgetState struct {
	Version      int
	Day          string
	Spent        int64
	Calls        int64
	InputTokens  int64 `json:",omitempty"`
	OutputTokens int64 `json:",omitempty"`
	Campaigns    map[string]campaignSpend
}

type ledger struct {
	mu                    sync.Mutex
	path                  string
	now                   func() time.Time
	dailyCap, campaignCap int64
	inputRate, outputRate *big.Rat
	maxOutput             int64
	state                 budgetState
	failed                error
}

type reservation struct {
	owner        *ledger
	id, day      string
	start        time.Time
	input, spent int64
}

// Interpret configuration as decimal dollars. Floor caps and ceil each call's
// combined charge in nanodollars, without intermediate float rounding.
func scaledPrice(v float64, scale int64) (*big.Rat, error) {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, errors.New("invalid LLM budget or price")
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(v, 'g', -1, 64))
	if !ok {
		return nil, errors.New("invalid decimal price")
	}
	return r.Mul(r, big.NewRat(scale, 1)), nil
}

func capUnits(v float64) (int64, error) {
	r, err := scaledPrice(v, nanoUSD)
	if err != nil {
		return 0, err
	}
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if !n.IsInt64() {
		return 0, errors.New("LLM budget out of range")
	}
	return n.Int64(), nil
}

func (l *ledger) charge(u Usage) (int64, error) {
	if u.Input < 0 || u.Output < 0 {
		return 0, errors.New("negative LLM token count")
	}
	in := new(big.Rat).Mul(l.inputRate, big.NewRat(u.Input, 1))
	out := new(big.Rat).Mul(l.outputRate, big.NewRat(u.Output, 1))
	total := in.Add(in, out)
	var n, rem big.Int
	n.QuoRem(total.Num(), total.Denom(), &rem)
	if rem.Sign() != 0 {
		n.Add(&n, big.NewInt(1))
	}
	if !n.IsInt64() {
		return 0, errDailyCap
	}
	return n.Int64(), nil
}

func newLedger(dir string, cfg Config) (*ledger, error) {
	if dir == "" || cfg.MaxTokensPerCall <= 0 {
		return nil, errors.New("invalid LLM ledger configuration")
	}
	l := &ledger{path: filepath.Join(dir, ledgerName), now: time.Now, maxOutput: int64(cfg.MaxTokensPerCall)}
	var err error
	if l.dailyCap, err = capUnits(cfg.DailyBudgetUSD); err != nil {
		return nil, err
	}
	if l.campaignCap, err = capUnits(cfg.CampaignBudgetUSD); err != nil {
		return nil, err
	}
	if l.inputRate, err = scaledPrice(cfg.InputUSDPerMillion, nanoUSD/1_000_000); err != nil {
		return nil, err
	}
	if l.outputRate, err = scaledPrice(cfg.OutputUSDPerMillion, nanoUSD/1_000_000); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(l.path)
	if errors.Is(err, os.ErrNotExist) {
		l.state = budgetState{Version: 1, Day: l.now().UTC().Format(time.DateOnly), Campaigns: make(map[string]campaignSpend)}
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, errors.New("unsafe LLM ledger file")
	}
	data, err := os.ReadFile(l.path)
	if err != nil {
		return nil, err
	}
	var disk struct{ State budgetState }
	if err = json.Unmarshal(data, &disk); err != nil {
		return nil, err
	}
	l.state = disk.State
	canonical, err := l.encode()
	s := &l.state
	_, dateErr := time.Parse(time.DateOnly, s.Day)
	if err != nil || !bytes.Equal(data, canonical) || dateErr != nil || s.Version != 1 ||
		s.Spent < 0 || s.Calls < 0 || s.InputTokens < 0 || s.OutputTokens < 0 || s.Campaigns == nil || (s.Calls == 0 && s.Spent != 0) {
		return nil, errors.New("invalid LLM ledger")
	}
	for id, c := range s.Campaigns {
		if id == "" || c.Spent < 0 || c.Start.IsZero() || c.Last.Before(c.Start) || c.Last.UTC().Format(time.DateOnly) > s.Day {
			return nil, errors.New("invalid LLM campaign ledger")
		}
	}
	return l, nil
}

func (l *ledger) encode() ([]byte, error) {
	data, err := json.Marshal(l.state)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		State json.RawMessage
		Sum   string
	}{data, fmt.Sprintf("%x", sha256.Sum256(data))})
}

// A write failure can leave the commit outcome uncertain. Latch it so no
// further request can spend against this in-memory copy.
func (l *ledger) commit() error {
	l.failed = l.save()
	return l.failed
}

func (l *ledger) save() error {
	data, err := l.encode()
	if err != nil {
		return err
	}
	dir := filepath.Dir(l.path)
	f, err := os.CreateTemp(dir, ".llm-budget-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), l.path); err != nil || runtime.GOOS == "windows" {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func (l *ledger) advance(now time.Time) error {
	if l.failed != nil {
		return l.failed
	}
	day := now.Format(time.DateOnly)
	s := &l.state
	if day < s.Day {
		return errors.New("LLM ledger clock moved backwards")
	}
	if day > s.Day {
		s.Day, s.Spent, s.Calls = day, 0, 0
		s.InputTokens, s.OutputTokens = 0, 0
	}
	for id, c := range s.Campaigns {
		if now.Sub(c.Last) >= retention {
			delete(s.Campaigns, id)
		}
	}
	return nil
}

func (l *ledger) reserve(id string, inputUpper int64) (*reservation, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id == "" || !utf8.ValidString(id) {
		return nil, errors.New("invalid LLM campaign ID")
	}
	now := l.now().UTC()
	if err := l.advance(now); err != nil {
		return nil, err
	}
	cost, err := l.charge(Usage{Input: inputUpper, Output: l.maxOutput})
	if err != nil {
		return nil, err
	}
	s := &l.state
	if cost > l.dailyCap-s.Spent || s.Calls == math.MaxInt64 {
		return nil, errDailyCap
	}
	c, ok := s.Campaigns[id]
	if cost > l.campaignCap-c.Spent {
		return nil, errCampaignCap
	}
	if !ok {
		c.Start = now
	}
	if now.After(c.Last) {
		c.Last = now
	}
	c.Spent += cost
	s.Campaigns[id] = c
	s.Spent += cost
	s.Calls++
	if err := l.commit(); err != nil {
		return nil, err
	}
	return &reservation{owner: l, id: id, day: s.Day, start: c.Start, input: inputUpper, spent: cost}, nil
}

func (l *ledger) settle(r *reservation, u Usage) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r == nil || r.owner != l {
		return errors.New("invalid or settled LLM reservation")
	}
	r.owner = nil
	if u.Input > r.input || u.Output > l.maxOutput {
		l.failed = errors.New("LLM usage exceeded reservation bounds")
		return l.failed
	}
	actual, err := l.charge(u)
	if err != nil {
		return err
	}
	now := l.now().UTC()
	if err := l.advance(now); err != nil {
		return err
	}
	s := &l.state
	c, ok := s.Campaigns[r.id]
	if !ok || !c.Start.Equal(r.start) {
		return errors.New("expired LLM reservation")
	}
	refund := r.spent - actual
	previous := c
	if r.day == s.Day {
		s.Spent -= refund
		s.InputTokens += u.Input
		s.OutputTokens += u.Output
	}
	c.Spent -= refund
	if now.After(c.Last) {
		c.Last = now
	}
	s.Campaigns[r.id] = c
	if err := l.commit(); err != nil {
		s.Campaigns[r.id] = previous
		if r.day == s.Day {
			s.Spent += refund
			s.InputTokens -= u.Input
			s.OutputTokens -= u.Output
		}
		return err
	}
	return nil
}

func (l *ledger) snapshot() (float64, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.now().UTC().Format(time.DateOnly) > l.state.Day {
		return 0, 0
	}
	return float64(l.state.Spent) / nanoUSD, l.state.Calls
}
