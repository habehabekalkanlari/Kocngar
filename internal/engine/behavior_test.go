package engine

import (
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestBehaviorSignals(t *testing.T) {
	start := time.Unix(1700000000, 0)
	check := func(t *testing.T, b *behavior, sec int, method, target, agent, source string, prior int, want ...string) {
		t.Helper()
		r := httptest.NewRequest(method, target, nil)
		r.Header.Set("User-Agent", agent)
		path := r.URL.Path
		var got []string
		b.track(r, path, Route(path), path, r.URL.RawQuery, prior, source, "local", start.Add(time.Duration(sec)*time.Second), func(s string) {
			got = append(got, s)
		})
		if !slices.Equal(got, want) {
			t.Fatalf("at %ds %s %s: got %v, want %v", sec, method, target, got, want)
		}
	}
	t.Run("framework_name", func(t *testing.T) {
		var b behavior
		check(t, &b, 0, "GET", "/", "Browser", "", 0)
		check(t, &b, 1, "GET", "/", "CaIrN/1", "", 0, "framework_name")
		check(t, &b, 2, "GET", "/", "CaIrN/1", "", 0)
	})
	t.Run("ssrf_probe", func(t *testing.T) {
		var b behavior
		check(t, &b, 0, "GET", "/?url=https://localhost.example.org", "", "", 0)
		check(t, &b, 1, "GET", "/?note=http://localhost", "", "", 0)
		check(t, &b, 2, "GET", "/?url=http%253A%252F%252Flocalhost", "", "", 0, "ssrf_probe")
		check(t, &b, 32, "GET", "/?callback=http://[::1]", "", "", 0)
		check(t, &b, 33, "GET", "/?callback=http://[::1]", "", "", 0, "ssrf_probe")
	})
	t.Run("account_burst", func(t *testing.T) {
		var b behavior
		check(t, &b, 0, "POST", "/signup", "", "", 0)
		check(t, &b, 1, "POST", "/signup", "", "", 0)
		check(t, &b, 2, "GET", "/signup", "", "", 0)
		check(t, &b, 11, "POST", "/signup", "", "", 0)
		check(t, &b, 12, "POST", "/register", "", "", 0)
		check(t, &b, 21, "POST", "/signup", "", "", 0, "account_burst")
	})
	t.Run("dead_end_revisit", func(t *testing.T) {
		var b behavior
		check(t, &b, 0, "GET", "/item?q=a", "", "", 0)
		check(t, &b, 1, "GET", "/", "", "", 404)
		check(t, &b, 59, "GET", "/item?q=b", "", "", 200)
		check(t, &b, 60, "GET", "/item?q=a", "", "", 200)
		check(t, &b, 61, "GET", "/other?q=b", "", "", 200)
		check(t, &b, 62, "GET", "/item?q=b", "", "", 200, "dead_end_revisit")
		check(t, &b, 63, "GET", "/", "", "", 403)
		check(t, &b, 3663, "GET", "/item?q=c", "", "", 200)
	})
	t.Run("credential_reuse_fast", func(t *testing.T) {
		b := behavior{issued: start, access: "local_token"}
		check(t, &b, 1, "POST", "/login", "", "local_document", 0)
		check(t, &b, 1, "POST", "/login", "", "other_token", 0)
		check(t, &b, 2, "GET", "/login", "", "local_token", 0)
		check(t, &b, 30, "POST", "/login", "", "local_token", 0, "credential_reuse_fast")
		check(t, &b, 31, "POST", "/login", "", "local_token", 0)
	})
	t.Run("think_burst_cadence", func(t *testing.T) {
		var b behavior
		for _, base := range []int{0, 20, 27} {
			check(t, &b, base, "GET", "/api", "", "", 0)
			for i := 1; i <= 4; i++ {
				var want []string
				if base == 27 && i == 4 {
					want = []string{"think_burst_cadence"}
				}
				check(t, &b, base+i, "GET", "/api", "", "", 403, want...)
			}
		}
	})
}
