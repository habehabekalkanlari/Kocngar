package originpolicy

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
	"go.yaml.in/yaml/v3"
)

func TestConfig(t *testing.T) {
	var cfg Config
	if err := yaml.Unmarshal([]byte("api_per_minute: 1\nprivate_prefix: /Secure/\nchallenge_score: 20"), &cfg); err != nil {
		t.Fatal(err)
	}
	d := engine.Decision{Route: "allowlisted", State: "observe"}
	for _, enabled := range []bool{false, true} {
		cfg.Enabled = enabled
		p, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			path string
			auth bool
			want int
		}{
			{"/secure", false, 403}, {"/SECURE/a", false, 403}, {"/secure/", true, 0},
			{"/securely", false, 0}, {"/public/../secure", false, 403}, {"/secure/../public", false, 403},
			{"//secure", false, 403}, {"/./secure", false, 403}, {`/\secure`, false, 403},
			{"/%73ecure", false, 403}, {"/secure%252fdata", false, 403}, {"/secure;x/a", false, 403},
			{"/api", false, 0}, {"/api/data", true, 429},
		} {
			want := tc.want
			if !enabled {
				want = 0
			}
			got, reason := p.Check(d, tc.path, tc.auth, time.Time{})
			if got != want || (got == 0) != (reason == "") {
				t.Errorf("%s: got %d %q, want %d", tc.path, got, reason, want)
			}
		}
	}
	for _, bad := range []Config{{PrivatePrefix: "relative"}, {PrivatePrefix: "/a/../b"}, {APIPerMinute: -1}, {ChallengeScore: 101}} {
		if _, err := New(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestRisk(t *testing.T) {
	p, err := New(Config{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	d := engine.Decision{Score: 25, Evidence: []string{"auth_failures", "auth_sequence", "tooling", "sensitive", "decayed_intent"}}
	check := func(path string, want int) {
		t.Helper()
		if got, reason := p.Check(d, path, true, time.Time{}); got != want {
			t.Errorf("%s: got %d %s, want %d", path, got, reason, want)
		}
	}
	d.Signals = []string{"auth_failures"}
	check("/admin", 0)
	d.Signals = []string{"walking"}
	check("/admin/users", 403)
	check("/api/account", 403)
	check("/account", 403)
	check("/payments", 0)
	check("/administrator", 0)
	d.Score--
	check("/admin", 0)
}

func TestQuota(t *testing.T) {
	p, err := New(Config{Enabled: true, APIPerMinute: 10})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(120, 0)
	check := func(id string, at time.Time) int {
		status, _ := p.Check(engine.Decision{ID: id}, "/api/items", false, at)
		return status
	}
	var wg sync.WaitGroup
	var passed atomic.Int32
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if check("client", now) == 0 {
				passed.Add(1)
			}
		}()
	}
	wg.Wait()
	if passed.Load() != 10 || check("client", now.Add(-time.Minute)) != 429 {
		t.Fatal("quota exceeded or reset early")
	}
	for i := 1; i < maxClients; i++ {
		if check(strconv.Itoa(i), now) != 0 {
			t.Fatal("unrelated client blocked")
		}
	}
	if check("new", now) != 0 || check("client", now) != 429 || check("1", now) != 0 || check("new", now.Add(time.Minute)) != 0 {
		t.Fatal("incorrect saturation or rollover")
	}
}
