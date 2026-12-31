package llm

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func ledgerConfig() Config {
	return Config{
		DailyBudgetUSD: 1, CampaignBudgetUSD: .5,
		InputUSDPerMillion: 10000, OutputUSDPerMillion: 20000,
		MaxTokensPerCall: 5,
	}
}

func openTestLedger(t *testing.T, dir string, cfg Config) *ledger {
	t.Helper()
	l, err := newLedger(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func checkBudget(t *testing.T, l *ledger, want float64, count int64) {
	t.Helper()
	if spent, calls := l.snapshot(); spent != want || calls != count {
		t.Fatalf("got ($%g, %d), want ($%g, %d)", spent, calls, want, count)
	}
}

func TestBudgetConcurrentCaps(t *testing.T) {
	dir := t.TempDir()
	l := openTestLedger(t, dir, ledgerConfig())
	for _, tc := range []struct {
		id     string
		capErr error
	}{{"first", errCampaignCap}, {"second", errDailyCap}} {
		results := make(chan error, 32)
		for range cap(results) {
			go func() {
				_, err := l.reserve(tc.id, 0)
				results <- err
			}()
		}
		accepted := 0
		for range cap(results) {
			if err := <-results; err == nil {
				accepted++
			} else if !errors.Is(err, tc.capErr) {
				t.Errorf("unexpected rejection: %v", err)
			}
		}
		if accepted != 5 {
			t.Fatalf("accepted %d reservations", accepted)
		}
	}
	checkBudget(t, openTestLedger(t, dir, ledgerConfig()), 1, 10)
}

func TestBudgetRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := ledgerConfig()
	l := openTestLedger(t, dir, cfg)
	r, err := l.reserve("a", 40)
	if err != nil {
		t.Fatal(err)
	}
	// A crash or failed request leaves the entire reservation charged.
	restarted := openTestLedger(t, dir, cfg)
	checkBudget(t, restarted, .5, 1)
	if _, err := restarted.reserve("a", 1); !errors.Is(err, errCampaignCap) {
		t.Fatal(err)
	}
	if err := l.settle(r, Usage{Input: 8, Output: 1}); err != nil {
		t.Fatal(err)
	}
	if err := l.settle(r, Usage{}); err == nil {
		t.Fatal("duplicate refund")
	}
	checkBudget(t, openTestLedger(t, dir, cfg), .1, 1)
}

func TestBudgetUTCRollover(t *testing.T) {
	dir := t.TempDir()
	cfg := ledgerConfig()
	l := openTestLedger(t, dir, cfg)
	now := time.Now().UTC().Truncate(24 * time.Hour).Add(24*time.Hour - time.Second).In(time.FixedZone("east", 3600))
	l.now = func() time.Time { return now }
	r, err := l.reserve("a", 40)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	checkBudget(t, l, 0, 0)
	if _, err := l.reserve("a", 1); !errors.Is(err, errCampaignCap) {
		t.Fatal(err)
	}
	if _, err := l.reserve("b", 10); err != nil {
		t.Fatal(err)
	}
	if err := l.settle(r, Usage{Input: 38, Output: 1}); err != nil {
		t.Fatal(err)
	}
	checkBudget(t, l, .2, 1)
	l = openTestLedger(t, dir, cfg)
	l.now = func() time.Time { return now }
	now = now.Add(48*time.Hour - time.Second)
	if _, err := l.reserve("a", 1); !errors.Is(err, errCampaignCap) {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	if _, err := l.reserve("a", 40); err != nil {
		t.Fatal(err)
	}
}

func TestBudgetConservativeRounding(t *testing.T) {
	cfg := ledgerConfig()
	cfg.DailyBudgetUSD = 2.99e-9
	cfg.InputUSDPerMillion, cfg.OutputUSDPerMillion = .0006, .0001
	l := openTestLedger(t, t.TempDir(), cfg)
	r, err := l.reserve("a", 1) // 1.1 nanodollars
	if err != nil {
		t.Fatal(err)
	}
	checkBudget(t, l, 2e-9, 1)
	if err := l.settle(r, Usage{Input: 1, Output: 1}); err != nil {
		t.Fatal(err)
	}
	checkBudget(t, l, 1e-9, 1)
	for _, input := range []int64{1, math.MaxInt64} {
		if _, err := l.reserve("a", input); !errors.Is(err, errDailyCap) {
			t.Fatalf("input %d: %v", input, err)
		}
	}
}

func TestBudgetMalformed(t *testing.T) {
	dir := t.TempDir()
	l := openTestLedger(t, dir, ledgerConfig())
	if _, err := l.reserve("a", 10); err != nil {
		t.Fatal(err)
	}
	l.state.Spent++
	data, err := l.encode()
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-3] ^= 1
	for _, bad := range [][]byte{nil, []byte(`{}`), []byte(`{"State":`), data} {
		if err := os.WriteFile(l.path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := newLedger(dir, ledgerConfig()); err == nil {
			t.Fatal("accepted corrupt ledger")
		}
	}
}

func TestBudgetSettlementWriteFailure(t *testing.T) {
	dir := t.TempDir()
	l := openTestLedger(t, dir, ledgerConfig())
	r, err := l.reserve("a", 40)
	if err != nil {
		t.Fatal(err)
	}
	path := l.path
	l.path = filepath.Join(dir, "missing", ledgerName)
	if err := l.settle(r, Usage{Input: 1, Output: 1}); err == nil {
		t.Fatal("ignored write failure")
	}
	l.path = path
	if _, err := l.reserve("b", 1); err == nil {
		t.Fatal("continued after write failure")
	}
	checkBudget(t, l, .5, 1)
	checkBudget(t, openTestLedger(t, dir, ledgerConfig()), .5, 1)
}
