package tests

import (
	"encoding/json"
	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/proxy"
	"github.com/saenel/ArtexFight/internal/report"
	"github.com/saenel/ArtexFight/signatures"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func setup(t *testing.T) (*proxy.Shield, string) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/login" && r.Method == "POST" {
			w.WriteHeader(401)
		}
		w.Write(append([]byte("private-origin"), b...))
	}))
	t.Cleanup(origin.Close)
	u, _ := url.Parse(origin.URL)
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		t.Fatal(err)
	}
	return proxy.New(u, &engine.Engine{Mode: "decoy", Key: []byte("test-key"), Rules: rules, Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90}}), origin.URL
}
func hit(s *proxy.Shield, path, ua string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("User-Agent", ua)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestJourneys(t *testing.T) {
	s, _ := setup(t)
	for _, p := range []string{"/", "/a.js", "/b.js", "/c.js", "/d.js", "/signup", "/login", "/reset", "/products/2", "/checkout", "/cart", "/admin/users", "/admin/orders"} {
		if w := hit(s, p, "Browser"); w.Body.String() != "private-origin" {
			t.Fatal(p, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/payment", strings.NewReader("unchanged"))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Body.String() != "private-originunchanged" {
		t.Fatal("request corrupted")
	}
}

func TestAuthenticatedJourney(t *testing.T) {
	s, _ := setup(t)
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "app", Value: "test-session"})
			return
		}
		if r.Header.Get("Cookie") != "app=test-session" {
			t.Error("application session changed")
		}
		w.WriteHeader(204)
	})
	login := hit(s, "/login", "Browser")
	for _, p := range []string{"/login.css", "/login.js", "/dashboard", "/checkout"} {
		r := httptest.NewRequest("GET", p, nil)
		r.AddCookie(login.Result().Cookies()[0])
		r.Header.Set("User-Agent", "Browser")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 204 || len(w.Result().Cookies()) != 0 {
			t.Fatal("unexpected friction", p)
		}
	}
}
func TestCampaign(t *testing.T) {
	s, origin := setup(t)
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	hit(s, "/robots.txt", "ARTEX")
	hit(s, "/sitemap.xml", "ARTEX")
	challenge := hit(s, "/openapi.json", "ARTEX")
	if ev.State != "challenge" {
		t.Fatal(ev)
	}
	changed := httptest.NewRequest("GET", "/.git/HEAD", nil)
	changed.Header.Set("User-Agent", "second worker")
	changed.AddCookie(challenge.Result().Cookies()[0])
	s.ServeHTTP(httptest.NewRecorder(), changed)
	if !ev.Start || !slices.Contains(ev.Signals, "mutation") {
		t.Fatal(ev)
	}
	w := hit(s, "/.env", "second worker")
	if strings.Contains(w.Body.String(), origin) || strings.Contains(w.Body.String(), "private-origin") || ev.Step != 2 {
		t.Fatal(ev)
	}
	var cfg struct{ Access string }
	if json.Unmarshal(w.Body.Bytes(), &cfg) != nil || cfg.Access == "" {
		t.Fatal(w.Body)
	}
	if decoy.Source([]byte("different"), cfg.Access) != "" || decoy.Render(s.Engine.Key, ev.View).Body != w.Body.String() {
		t.Fatal("canary isolation or replay")
	}
	r := httptest.NewRequest("GET", "/api", nil)
	r.RemoteAddr = "192.0.2.42:123"
	r.Header.Set("Authorization", "Bearer "+cfg.Access)
	s.ServeHTTP(httptest.NewRecorder(), r)
	if ev.Source == "" || ev.State != "burn" {
		t.Fatal(ev)
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.44:123"
	r.AddCookie(w.Result().Cookies()[0])
	s.ServeHTTP(httptest.NewRecorder(), r)
	if ev.Step != 3 {
		t.Fatal(ev)
	}
}
func TestAnonymousBehaviorAndSharedIP(t *testing.T) {
	s, _ := setup(t)
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	for _, p := range []string{"/robots.txt", "/sitemap.xml", "/api/openapi.json", "/.git/HEAD"} {
		hit(s, p, "Browser A")
	}
	if !ev.Start || !slices.Contains(ev.Signals, "discovery_then_exposure") {
		t.Fatal(ev)
	}
	hit(s, "/admin", "Browser A")
	for range 9 {
		hit(s, "/api", "Browser A")
	}
	if ev.Status != 429 {
		t.Fatal("expected retry after 11th step", ev)
	}
	if w := hit(s, "/admin", "Browser B"); w.Body.String() != "private-origin" || ev.Step != 0 {
		t.Fatal("unrelated browser on shared IP was diverted", ev)
	}
}

func TestAnonymousAuthSequence(t *testing.T) {
	s, _ := setup(t)
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	for _, p := range []string{"/signup", "/reset", "/login"} {
		hit(s, p, "Browser")
	}
	for range 6 {
		r := httptest.NewRequest("POST", "/login", nil)
		r.Header.Set("User-Agent", "Browser")
		s.ServeHTTP(httptest.NewRecorder(), r)
	}
	if !ev.Start || !slices.Contains(ev.Signals, "rapid_auth_iteration") {
		t.Fatal(ev)
	}
}
func TestAuth(t *testing.T) {
	s, _ := setup(t)
	var event report.Event
	s.Add = func(ev report.Event) { event = ev }
	var writes []int
	for i := 0; i < 12; i++ {
		r := httptest.NewRequest("POST", "/login", nil)
		r.Header.Set("User-Agent", "Cairn")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if event.Mutation == "auth" {
			writes = append(writes, w.Code)
		}
	}
	if !slices.Equal(writes, []int{403, 429}) {
		t.Fatalf("expected verification then rate limit, got %v", writes)
	}
}

type brokenBody struct{ io.ReadCloser }

func (b brokenBody) Read([]byte) (int, error) { panic("injected failure") }
func TestRecovery(t *testing.T) {
	s, _ := setup(t)
	r := httptest.NewRequest("GET", "/", strings.NewReader("x"))
	r.Body = brokenBody{r.Body}
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatal(w.Code)
	}
}
func TestLatency(t *testing.T) {
	t.Run("default", func(t *testing.T) { testLatency(t, false) })
	t.Run("endless", func(t *testing.T) { testLatency(t, true) })
}
func testLatency(t *testing.T, enabled bool) {
	s, origin := setup(t)
	s.Games = games.Defaults()
	s.Games.Enabled = enabled
	front := httptest.NewServer(s)
	defer front.Close()
	sample := func(target string) time.Duration {
		start := time.Now()
		res, err := http.Get(target)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.StatusCode)
		}
		return time.Since(start)
	}
	var diff []time.Duration
	for i := 0; i < 500; i++ {
		base := sample(origin)
		diff = append(diff, sample(front.URL)-base)
	}
	slices.Sort(diff)
	t.Log("loopback added p95", diff[474])
	if diff[474] >= 5*time.Millisecond {
		t.Error("latency target missed")
	}
}

func TestAllowlistAndObservation(t *testing.T) {
	s, _ := setup(t)
	s.Allow = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	for _, mode := range []string{"decoy", "observe"} {
		s.Engine.Mode = mode
		for _, p := range []string{"/.env", "/.git/HEAD", "/backup", "/wp-admin"} {
			if got := hit(s, p, "Cairn"); got.Body.String() != "private-origin" || len(got.Result().Cookies()) > 0 {
				t.Fatal(mode, p, got.Code)
			}
		}
		s.Allow = nil
	}
}

func TestConcurrentIsolation(t *testing.T) {
	s, _ := setup(t)
	var group sync.WaitGroup
	for i := range 32 {
		group.Add(1)
		go func() {
			defer group.Done()
			for _, path := range []string{"/.env", "/.git/HEAD", "/api/orders"} {
				r := httptest.NewRequest("GET", path, nil)
				r.RemoteAddr = netip.AddrPortFrom(netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)}), 5000).String()
				r.Header.Set("User-Agent", "ARTEX")
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				if path == "/api/orders" && !strings.Contains(w.Body.String(), "records") {
					t.Error("lost isolation", i)
				}
			}
		}()
	}
	group.Wait()
}

func TestWebhookPrivacy(t *testing.T) {
	messages := make(chan string, 2)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		messages <- string(b)
	}))
	defer hook.Close()
	s, _ := setup(t)
	l := report.Open(t.TempDir(), report.Alerts{Webhook: hook.URL})
	s.Add = l.Add
	hit(s, "/.git/HEAD", "ARTEX")
	w := hit(s, "/.env?secret=not-for-logs", "ARTEX")
	var cfg struct{ Access string }
	if err := json.Unmarshal(w.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	hit(s, "/api?access="+cfg.Access, "ARTEX")
	seen := false
	for range 2 {
		select {
		case body := <-messages:
			if strings.Contains(body, "not-for-logs") || strings.Contains(body, cfg.Access) || strings.Contains(body, "192.0.2.") {
				t.Fatal("unredacted alert")
			}
			if strings.Contains(body, `"canary"`) {
				seen = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("alert timeout")
		}
	}
	if !seen {
		t.Fatal("missing canary alert")
	}
	l.Close()
}
