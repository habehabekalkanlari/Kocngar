package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/proxy"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestEndlessConcurrentBudget(t *testing.T) {
	s, _ := endlessShield(t)
	s.Games.MaxResponses = 6
	var solves, stops atomic.Int32
	s.Add = func(e report.Event) {
		if e.Game == nil || decoy.Render(s.Engine.Key, e.View).Body == "" {
			t.Error("missing replay")
			return
		}
		if e.Game.Outcome == "solved" {
			solves.Add(1)
		}
		if e.Game.Stop == "responses" {
			stops.Add(1)
		}
	}
	hit(s, "/.env", "Browser")
	var clue solverCard
	if err := json.Unmarshal(hit(s, "/vault/1/clue", "Browser").Body.Bytes(), &clue); err != nil {
		t.Fatal(err)
	}
	path := "/vault/1/submit?answer=" + solveCard(t, clue)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() { defer wg.Done(); hit(s, path, "Browser") }()
	}
	wg.Wait()
	if solves.Load() != 1 || stops.Load() != 12 {
		t.Fatal(solves.Load(), stops.Load())
	}
}

func endlessShield(t *testing.T) (*proxy.Shield, *report.Event) {
	t.Helper()
	s, _ := setup(t)
	cfg := games.Defaults()
	cfg.Enabled = true
	s.Games = cfg
	s.Engine.Limits = engine.Thresholds{Challenge: 20, Decoy: 25, Burn: 90}
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("private-origin"))
	})
	return s, &ev
}

func TestEndlessBoundary(t *testing.T) {
	for _, name := range []string{"clean", "observe", "challenge", "owner", "allowlisted", "disabled"} {
		t.Run(name, func(t *testing.T) {
			s, ev := endlessShield(t)
			r := httptest.NewRequest("GET", "/.env", nil)
			r.Header.Set("User-Agent", "Browser")
			switch name {
			case "clean":
				r.URL.Path = "/products"
			case "observe", "challenge":
				s.Engine.Mode = name
			case "owner":
				s.Owner = "fixture"
				login := httptest.NewRequest("POST", "/.well-known/koc-owner", strings.NewReader("key=fixture"))
				login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				w := httptest.NewRecorder()
				s.ServeHTTP(w, login)
				if w.Code != 303 || len(w.Result().Cookies()) == 0 {
					t.Fatal("owner login failed")
				}
				r.AddCookie(w.Result().Cookies()[0])
			case "allowlisted":
				s.Allow = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
			case "disabled":
				s.Games.Enabled = false
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			switch name {
			case "challenge":
				if ev.State != "challenge" || w.Code != 429 || w.Body.String() != "Request paused. Please retry later.\n" {
					t.Fatalf("challenge changed: %s %d %s", ev.State, w.Code, w.Body)
				}
			case "disabled":
				want := decoy.Render(s.Engine.Key, ev.View)
				if !ev.Start || w.Code != want.Code || w.Body.String() != want.Body {
					t.Fatalf("ordinary decoy changed: %d %s", w.Code, w.Body)
				}
			default:
				if ev.State != "observe" || w.Code != 200 || w.Body.String() != "private-origin" {
					t.Fatalf("expected origin: %s %d %s", ev.State, w.Code, w.Body)
				}
			}
		})
	}
}

func TestEndlessCampaignIsolation(t *testing.T) {
	s, ev := endlessShield(t)
	s.Origin = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected origin request: %s %s", r.Method, r.URL.Path)
	})
	send := func(ip, ua, method, path, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = ip + ":1234"
		r.Header.Set("User-Agent", ua)
		r.Header.Set("Referer", "https://header-secret.invalid/<script>")
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		*ev = report.Event{}
		s.ServeHTTP(w, r)
		if ev.State != "decoy" && ev.State != "burn" {
			t.Fatalf("%s %s escaped diversion: %s", method, path, ev.State)
		}
		return w
	}
	campaign := func(ip, ua, otherID string) (string, string) {
		t.Helper()
		send(ip, ua, "GET", "/.git/HEAD", "auth-secret")
		id := ev.ID
		if !ev.Start || id == "" || id == otherID {
			t.Fatalf("expected independent diversion: %+v", ev)
		}
		var marker string
		for _, path := range []string{"/.env", "/vault", "/%3Cscript%3Epath-secret%3C/script%3E?q=query-secret"} {
			w := send(ip, ua, "GET", path, "auth-secret")
			var game struct {
				Level   int
				Kind    string
				Canary  string
				ClueURL string `json:"clue_url"`
			}
			if ev.ID != id || w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &game) != nil ||
				game.Level != 1 || game.Kind != "key_hunt" || game.Canary == "" {
				t.Fatalf("%s: unexpected game %d %s", path, w.Code, w.Body)
			}
			u, err := url.Parse(game.ClueURL)
			if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, `\`) {
				t.Fatalf("unsafe clue URL %q", game.ClueURL)
			}
			for _, secret := range []string{ip, "ua-secret", "path-secret", "query-secret", "header-secret", "auth-secret", "private-origin", otherID} {
				if secret != "" && strings.Contains(w.Body.String(), secret) {
					t.Fatalf("%s leaked %q", path, secret)
				}
			}
			if marker == "" {
				marker = game.Canary
			}
		}
		w := send(ip, ua, "POST", "/checkout", "auth-secret")
		if ev.ID != id || ev.Mutation != "checkout" || ev.WriteStep != 1 || strings.Contains(w.Body.String(), "key_hunt") {
			t.Fatalf("expected shadow write: %+v", ev)
		}
		return id, marker
	}
	first, marker := campaign("192.0.2.10", "Browser ua-secret-A", "")
	second, other := campaign("198.51.100.20", "Browser ua-secret-B", first)
	if marker == other {
		t.Fatal("campaigns shared a canary")
	}
	send("203.0.113.30", "New visitor", "GET", "/products", marker)
	if !strings.HasPrefix(ev.Source, first+"_") || ev.ID == first || ev.ID == second || !ev.Start {
		t.Fatalf("missing fresh diversion attributed to first campaign: %+v", ev)
	}
}
