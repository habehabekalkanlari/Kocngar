package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime/metrics"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestDecoyLoad(t *testing.T) {
	if os.Getenv("AF_LOAD_TEST") != "1" {
		t.Skip("set AF_LOAD_TEST=1 to run")
	}
	const sessions, browsers, posts = 2000, 8, 25
	s, origin := setup(t)
	front := httptest.NewServer(s)
	defer front.Close()
	client := front.Client()
	s.Max = 20 * time.Millisecond
	var mu sync.Mutex
	var waits []int64
	type attempt struct {
		id   string
		step int
	}
	busy := make(map[attempt]bool)
	s.Add = func(e report.Event) {
		if e.Step > 0 {
			mu.Lock()
			if e.Busy && e.Status == 429 && e.WaitMS == 0 && (e.State == "burn" || e.State == "decoy") {
				busy[attempt{e.ID, e.Step}] = true
			}
			waits = append(waits, e.WaitMS)
			mu.Unlock()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	post := func(url, body string, gate *sync.WaitGroup) (time.Duration, error) {
		r, err := http.NewRequestWithContext(ctx, "POST", url+"/checkout", strings.NewReader(body))
		gate.Done()
		gate.Wait()
		if err != nil {
			return 0, err
		}
		r.Header.Set("User-Agent", "Browser")
		start := time.Now()
		resp, err := client.Do(r)
		if err != nil {
			return 0, err
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		elapsed := time.Since(start)
		if err != nil || resp.StatusCode != 200 || string(data) != "private-origin"+body {
			return 0, fmt.Errorf("%s POST %s: status %d, read error %v or wrong body", url, body, resp.StatusCode, err)
		}
		return elapsed, nil
	}
	// Both paths use loopback HTTP and the same origin. Keep signed differences:
	// subtracting aggregate percentiles would lose within-pair variation.
	type sample struct{ direct, proxy, added time.Duration }
	pair := func(n int) (sample, error) {
		body := fmt.Sprintf("order-%d", n)
		var p sample
		var directErr error
		var gate sync.WaitGroup
		gate.Add(2)
		done := make(chan struct{})
		go func() {
			p.direct, directErr = post(origin, body, &gate)
			close(done)
		}()
		var err error
		p.proxy, err = post(front.URL, body, &gate)
		<-done
		if directErr != nil {
			return sample{}, directErr
		}
		p.added = p.proxy - p.direct
		return p, err
	}
	logPairs := func(label string, pairs []sample, elapsed time.Duration) time.Duration {
		var direct, proxy, added []time.Duration
		for _, p := range pairs {
			direct = append(direct, p.direct)
			proxy = append(proxy, p.proxy)
			added = append(added, p.added)
		}
		p95 := func(v []time.Duration) time.Duration {
			slices.Sort(v)
			return v[len(v)-1-len(v)/20]
		}
		delta := p95(added)
		t.Logf("%s pairs=%d elapsed=%s paired clean POST/s=%.0f p95 direct=%s proxy=%s added=%s",
			label, len(pairs), elapsed, float64(len(pairs))/elapsed.Seconds(), p95(direct), p95(proxy), delta)
		return delta
	}
	for i := range 20 {
		if _, err := pair(i); err != nil {
			t.Fatal(err)
		}
	}
	request := func(i int, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil).WithContext(ctx)
		r.RemoteAddr = fmt.Sprintf("198.18.%d.%d:5000", i/256, i%256)
		r.Header.Set("User-Agent", "ARTEX")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}

	// Stage all sessions at the challenge before releasing the mixed workload.
	ids := make(map[string]bool, sessions)
	staged := make([]*http.Cookie, sessions)
	stopBurstHeap := sampleLoadHeap(t, "burst including staging")
	defer stopBurstHeap()
	start := make(chan struct{})
	done := make(chan error, sessions+browsers)
	for i := range sessions {
		w := request(i, "/.git/HEAD", nil)
		cookies := w.Result().Cookies()
		if w.Code != 429 || len(cookies) != 1 || cookies[0].Name != "koc_session" {
			t.Fatalf("session %d: expected challenge with cookie, got %d", i, w.Code)
		}
		cookie := cookies[0]
		staged[i] = cookie
		id, _, ok := strings.Cut(cookie.Value, ".")
		if !ok || id == "" || ids[id] {
			t.Fatalf("session %d: invalid or duplicate identity", i)
		}
		ids[id] = true
		go func() {
			<-start
			for step := 1; step <= 2; step++ {
				w := request(i, "/.env", cookie)
				if w.Code == 429 {
					mu.Lock()
					shed := busy[attempt{id, step}]
					mu.Unlock()
					if shed && w.Header().Get("Retry-After") == "15" && w.Body.String() == `{"status":"maintenance","queue":"retry","retry_after":15}` {
						continue
					}
				}
				var cfg struct{ Access string }
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &cfg) != nil ||
					decoy.Source(s.Engine.Key, cfg.Access) != id+"_access_0" {
					done <- fmt.Errorf("session %d step %d: wrong decoy response (status %d)", i, step, w.Code)
					return
				}
			}
			done <- nil
		}()
	}
	pairs := make([]sample, browsers*posts)
	var clean sync.WaitGroup
	clean.Add(browsers)
	for i := range browsers {
		go func() {
			defer clean.Done()
			<-start
			for j := range posts {
				n := i*posts + j
				p, err := pair(n)
				if err != nil {
					done <- err
					return
				}
				pairs[n] = p
			}
			done <- nil
		}()
	}
	begin := time.Now()
	close(start)
	clean.Wait()
	cleanElapsed := time.Since(begin)
	var first error
	for n := range sessions + browsers {
		select {
		case err := <-done:
			if first == nil {
				first = err
			}
		case <-ctx.Done():
			t.Fatalf("load timed out after %d completed workers", n)
		}
	}
	elapsed := time.Since(begin)
	stopBurstHeap()
	if first != nil {
		t.Fatal(first)
	}
	if len(waits) != 2*sessions || len(s.Slots) != 0 {
		t.Fatalf("decoy events=%d occupied slots=%d", len(waits), len(s.Slots))
	}
	t.Logf("capacity retries: %d/%d", len(busy), len(waits))
	if len(busy) > len(waits)/20 {
		t.Fatal("more than 5% of burst renders shed")
	}
	slices.Sort(waits)
	peak := time.Duration(waits[len(waits)-1]) * time.Millisecond
	t.Logf("one-shot burst sessions=%d decoy requests=%d elapsed=%s shield throughput=%.0f req/s wait p95=%dms max=%s",
		sessions, len(waits), elapsed, float64(len(waits)+len(pairs))/elapsed.Seconds(),
		waits[len(waits)-1-len(waits)/20], peak)
	logPairs("burst release (includes drain)", pairs, cleanElapsed)
	// WaitMS includes scheduler delays; allow headroom on shared CI runners.
	firstWait, _ := slices.BinarySearch(waits, int64(1))
	if firstWait == len(waits) {
		t.Fatal("no decoy requests waited")
	}
	median := time.Duration(waits[firstWait+(len(waits)-firstWait)/2]) * time.Millisecond
	if median > s.Max+100*time.Millisecond || peak > s.Max+2*time.Second {
		t.Fatalf("delayed requests: median %s peak %s (configured cap %s)", median, peak, s.Max)
	}

	// Keep bounded decoy traffic running across warmup and every measured window.
	const workers = 32
	stopSteadyHeap := sampleLoadHeap(t, "steady including warmup")
	defer stopSteadyHeap()
	var load sync.WaitGroup
	load.Add(workers)
	defer func() {
		cancel()
		load.Wait()
	}()
	for i := range workers {
		go func() {
			defer load.Done()
			for j := i; ctx.Err() == nil; j = (j + workers) % sessions {
				w := request(j, "/.env", staged[j])
				if ctx.Err() == nil && (w.Code != 200 && w.Code != 429 || !json.Valid(w.Body.Bytes())) {
					t.Errorf("invalid steady decoy response: %d", w.Code)
					return
				}
			}
		}()
	}
	completed := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(waits)
	}
	for round := range 4 {
		before := completed()
		begin := time.Now()
		var window []sample
		for len(window) < 300 || time.Since(begin) < 300*time.Millisecond {
			p, err := pair(len(window))
			if err != nil {
				t.Fatal(err)
			}
			window = append(window, p)
		}
		elapsed := time.Since(begin)
		count := completed() - before
		if round == 0 {
			continue
		}
		if count < workers {
			t.Fatalf("insufficient concurrent decoy traffic: %d completions", count)
		}
		t.Logf("steady %d decoy completions=%d decoy req/s=%.0f", round, count, float64(count)/elapsed.Seconds())
		if logPairs(fmt.Sprintf("steady %d", round), window, elapsed) >= 5*time.Millisecond {
			t.Errorf("steady %d: paired added p95 must be <5ms", round)
		}
	}
}

// Sample process-wide heap objects, including the harness and origin. This is
// an observed high-water mark, not cumulative allocations or proxy-only usage.
func sampleLoadHeap(t *testing.T, label string) func() {
	samples := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	read := func() uint64 {
		metrics.Read(samples)
		return samples[0].Value.Uint64()
	}
	base := read()
	stop := make(chan struct{})
	result := make(chan uint64)
	go func() {
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		peak := base
		for {
			select {
			case <-ticker.C:
				peak = max(peak, read())
			case <-stop:
				result <- max(peak, read())
				return
			}
		}
	}()
	return sync.OnceFunc(func() {
		close(stop)
		peak := <-result
		t.Logf("%s process heap bytes: start=%d sampled peak=%d rise=%d", label, base, peak, peak-base)
	})
}
