package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/report"
)

// Controlled synthetic journeys, not an estimate of production prevalence.
// Recall requires diversion; a challenge alone counts as normal-user friction.
func TestValidation(t *testing.T) {
	const browser = "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36"
	discovery := "/robots.txt /sitemap.xml /api/openapi.json /.git/HEAD /.env /api /checkout"
	var client int
	for _, tc := range []struct {
		name, agent, steps string
		normal             bool
	}{
		{"unknown", "UnlistedClient/7", discovery, false},
		{"generic", browser, "/openapi.json /.env /dump.sql /admin /api /", false},
		{"anonymous", "", discovery, false},
		{"ARTEX", "ARTEX", discovery, false},
		{"Cairn", "Cairn", "/signup /reset POST:/login?retry=1 POST:/login?retry=2 /.git/HEAD /.env /api /", false},
		{"browse", browser, "/ /app.js /products/# /search?q=# /help", true},
		{"bots", "Googlebot/2.1", "/robots.txt /sitemap.xml / /products/# /catalog?page=#", true},
		{"account-retries", browser, "/login POST:/login?retry=1 POST:/login?retry=2 POST:/login /account", true},
		{"admin", browser, "/login POST:/login /admin /admin/users /admin/orders/#", true},
		{"checkout", browser, "/products/# POST:/cart /checkout POST:/payment /orders/#", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := setup(t)
			var event report.Event
			s.Add = func(e report.Event) { event = e }
			var calls, challenged, diverted, impacted, post, leaks int
			s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				switch {
				case r.URL.Path == "/login" && r.URL.Query().Has("retry"):
					w.WriteHeader(401)
				case r.URL.Path == "/login" && r.Method == "POST":
					http.SetCookie(w, &http.Cookie{Name: "app", Value: "active", Path: "/"})
				case r.URL.Path == "/.env", r.URL.Path == "/.git/HEAD", r.URL.Path == "/dump.sql":
					w.WriteHeader(404)
				}
			})
			n := 32
			if tc.normal {
				n = 220
			}
			for i := range n {
				client++
				jar, _ := cookiejar.New(nil)
				var paused, routed bool
				for _, step := range strings.Fields(tc.steps) {
					method, path, ok := strings.Cut(step, ":")
					if !ok {
						method, path = "GET", step
					}
					path = strings.ReplaceAll(path, "#", fmt.Sprint(100+i))
					r := httptest.NewRequest(method, "https://shop.test"+path, nil)
					r.RemoteAddr = fmt.Sprintf("192.0.%d.%d:4000", client/250, 1+client%250)
					r.Header.Set("User-Agent", tc.agent)
					for _, c := range jar.Cookies(r.URL) {
						r.AddCookie(c)
					}
					w := httptest.NewRecorder()
					event = report.Event{}
					calls = 0
					s.ServeHTTP(w, r)
					jar.SetCookies(r.URL, w.Result().Cookies())
					if routed {
						post++
						leaks += calls
					}
					switch event.State {
					case "observe":
						if calls != 1 {
							t.Fatal("missing origin call", path)
						}
						continue
					case "challenge":
						paused = true
					case "decoy", "burn":
						routed = true
					default:
						t.Fatalf("%s: unexpected state %q", path, event.State)
					}
					if calls != 0 {
						t.Errorf("%s reached origin during %s", path, event.State)
					}
				}
				if paused {
					challenged++
				}
				if routed {
					diverted++
				}
				if paused || routed {
					impacted++
				}
			}
			if tc.normal {
				t.Logf("false positives=%d/%d challenged=%d diverted=%d", impacted, n, challenged, diverted)
			} else {
				t.Logf("recall=%d/%d challenged=%d post-diversion requests=%d origin calls=%d", diverted, n, challenged, post, leaks)
			}
			if leaks != 0 {
				t.Error("origin reached after diversion")
			}
		})
	}
}

func TestValidationDecoyReplay(t *testing.T) {
	s, _ := setup(t)
	var calls int
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(200)
	})
	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/api/openapi.json", "/.git/HEAD"} {
		hit(s, path, "Browser")
	}
	var cfg struct{ Access string }
	if err := json.Unmarshal(hit(s, "/.env", "Browser").Body.Bytes(), &cfg); err != nil || cfg.Access == "" {
		t.Fatal("missing decoy canary", err)
	}
	calls = 0
	r := httptest.NewRequest("GET", "/api", nil)
	r.RemoteAddr = "192.0.2.44:4000"
	r.Header.Set("Authorization", "Bearer "+cfg.Access)
	s.ServeHTTP(httptest.NewRecorder(), r)
	t.Logf("cross-client decoy replay: origin calls=%d/1", calls)
	if calls != 0 {
		t.Fatal("decoy replay reached origin")
	}
}
