package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
)

func TestDecoySoak(t *testing.T) {
	raw := os.Getenv("AF_SOAK_DURATION")
	if raw == "" {
		t.Skip("set AF_SOAK_DURATION, e.g. 5s or 4h")
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 {
		t.Fatalf("invalid AF_SOAK_DURATION %q", raw)
	}

	q := newQuarantineFixture(t)
	q.shield.Max = 20 * time.Millisecond
	var leaks atomic.Int64
	origin := q.shield.Origin
	q.shield.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/checkout" || r.UserAgent() != "Browser" {
			leaks.Add(1)
		}
		origin.ServeHTTP(w, r)
	})
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate distinct peers while keeping both HTTP hops on loopback.
		r.RemoteAddr = r.Header.Get("X-Test-Peer")
		r.Header.Del("X-Test-Peer")
		q.shield.ServeHTTP(w, r)
	}))
	defer front.Close()
	client := front.Client()
	client.Timeout = 3 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	send := func(peer, path, payload string, cookie *http.Cookie, status int) (*http.Response, string, error) {
		method, ua := "GET", "ARTEX"
		if payload != "" {
			method, ua = "POST", "Browser"
		}
		req, err := http.NewRequest(method, front.URL+path, strings.NewReader(payload))
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("X-Test-Peer", peer)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
		if err != nil || len(body) > 65536 || resp.StatusCode != status {
			return nil, "", fmt.Errorf("%s: status=%d want=%d bytes=%d read=%v", path, resp.StatusCode, status, len(body), err)
		}
		return resp, string(body), nil
	}

	start := time.Now()
	var baseline runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&baseline)
	workers := runtime.NumGoroutine()
	var rounds, slow int64
	var peak time.Duration
	report := func() {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		g := runtime.NumGoroutine()
		t.Logf("elapsed=%s clean=%d decoys=%d origin=%d leaks=%d clean_max=%s slow=%d heap=%d goroutines=%d",
			time.Since(start), rounds, rounds*2, q.hits.Load(), leaks.Load(), peak, slow, m.HeapAlloc, g)
		if m.HeapAlloc > baseline.HeapAlloc+128<<20 || g > workers+32 {
			t.Fatal("live heap or goroutine growth exceeded soak budget")
		}
		if slow*100 > rounds {
			t.Fatal("more than 1% of clean requests exceeded 250ms")
		}
	}
	// The engine retains peers for six hours. Limit each four-hour shard
	// to about 7,200 distinct sessions so normal retention fits the budget.
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	nextReport := start.Add(time.Minute)
	clean := make(chan error, 1)
	for {
		n := rounds + 1
		peer := fmt.Sprintf("198.18.%d.%d:5000", n/256%256, n%256)
		resp, _, err := send(peer, "/.git/HEAD", "", nil, 429)
		if err != nil {
			t.Fatal(err)
		}
		cookies := resp.Cookies()
		if len(cookies) != 1 || cookies[0].Name != "koc_session" {
			t.Fatal("missing challenge session")
		}
		id, _, ok := strings.Cut(cookies[0].Value, ".")
		if !ok || id == "" {
			t.Fatal("invalid challenge session")
		}
		// One concurrent checkout per round; join before reading metrics.
		go func() {
			order := fmt.Sprintf("order-%d", n)
			begin := time.Now()
			r, body, err := send("192.0.2.1:5000", "/checkout", order, nil, 200)
			elapsed := time.Since(begin)
			peak = max(peak, elapsed)
			if elapsed > 250*time.Millisecond {
				slow++
			}
			if err == nil && (body != "POST /checkout\n"+order || len(r.Cookies()) != 0) {
				err = fmt.Errorf("checkout %d corrupted or challenged", n)
			}
			clean <- err
		}()
		var diversionErr error
		for range 2 {
			_, body, err := send(peer, "/.env", "", cookies[0], 200)
			if err != nil {
				diversionErr = err
				break
			}
			var cfg struct{ Access string }
			if json.Unmarshal([]byte(body), &cfg) != nil || decoy.Source(q.shield.Engine.Key, cfg.Access) != id+"_access_0" {
				diversionErr = fmt.Errorf("wrong decoy canary for round %d", n)
				break
			}
		}
		cleanErr := <-clean
		if cleanErr != nil || diversionErr != nil || leaks.Load() != 0 || q.hits.Load() != n {
			t.Fatalf("round=%d clean=%v decoy=%v origin=%d leaks=%d", n, cleanErr, diversionErr, q.hits.Load(), leaks.Load())
		}
		rounds = n
		if time.Since(start) >= duration {
			report()
			return
		}
		if time.Now().After(nextReport) {
			report()
			nextReport = time.Now().Add(time.Minute)
		}
		<-tick.C
	}
}
