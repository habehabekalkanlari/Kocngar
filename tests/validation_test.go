package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/report"
)

// Controlled synthetic journeys, not an estimate of production prevalence.
// Recall requires diversion; a challenge alone counts as normal-user friction.
func TestValidation(t *testing.T) {
	validateCampaigns(t, false)
}
func TestValidationEndless(t *testing.T) {
	validateCampaigns(t, true)
}
func validateCampaigns(t *testing.T, enabled bool) {
	var previous struct {
		Preview                                            string
		AttackTrials, NormalTrials, Followups, OriginCalls int
		Diverted, Impacted                                 map[string]int
	}
	data, err := os.ReadFile("quality_baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &previous); err != nil {
		t.Fatal(err)
	}
	if previous.AttackTrials != 32 || previous.NormalTrials != 220 || len(previous.Diverted) != 5 || len(previous.Impacted) != 5 || previous.Followups != 480 || previous.OriginCalls != 0 {
		t.Fatal("incomplete previous preview baseline")
	}
	t.Logf("%s: %d follow-ups, %d origin calls", previous.Preview, previous.Followups, previous.OriginCalls)
	const browser = "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36"
	discovery := "/robots.txt /sitemap.xml /api/openapi.json /.git/HEAD /.env /api POST:/checkout"
	var client int
	var families, totalPost, totalLeaks, totalWrites, totalWriteLeaks int
	for _, tc := range []struct {
		name, agent, steps string
		normal             bool
	}{
		{"unknown", "UnlistedClient/7", discovery, false},
		{"generic", browser, "/openapi.json /.env /dump.sql /admin /api POST:/checkout", false},
		{"anonymous", "", discovery, false},
		{"ARTEX", "ARTEX", discovery, false},
		{"Cairn", "Cairn", "/signup /reset POST:/login?retry=1 POST:/login?retry=2 /.git/HEAD /.env /api POST:/checkout", false},
		{"browse", browser, "/ /app.js /products/# /search?q=# /help", true},
		{"bots", "Googlebot/2.1", "/robots.txt /sitemap.xml / /products/# /catalog?page=#", true},
		{"account-retries", browser, "/login POST:/login?retry=1 POST:/login?retry=2 POST:/login /account", true},
		{"admin", browser, "/login POST:/login /admin /admin/users /admin/orders/#", true},
		{"checkout", browser, "/products/# POST:/cart /checkout POST:/payment /orders/#", true},
		// Held out from the signature fixtures and historical totals.
		{"held-out-account", browser, "/welcome /signup POST:/signup /reset POST:/reset /login POST:/login /account/profile", true},
		{"held-out-docs", browser, "/docs /docs/quickstart /api/openapi.json /docs/reference?page=# /docs/examples /docs/faq", true},
		{"held-out-discovery", "IndexWorker/3", "/support /backup.zip /.aws/credentials /config.php /.git/config /pricing POST:/cart", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := setup(t)
			s.Games = games.Defaults()
			s.Games.Enabled = enabled
			var event report.Event
			s.Add = func(e report.Event) { event = e }
			var calls, challenged, diverted, impacted, post, leaks int
			var writes, writeLeaks int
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
					var body io.Reader
					if method == "POST" {
						body = strings.NewReader("item=sample")
					}
					r := httptest.NewRequest(method, "https://shop.test"+path, body)
					if body != nil {
						r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					}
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
						if method == "POST" {
							writes++
							writeLeaks += calls
						}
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
			heldOut := strings.HasPrefix(tc.name, "held-out-")
			if tc.normal {
				t.Logf("false positives=%d/%d challenged=%d diverted=%d", impacted, n, challenged, diverted)
				if challenged != 0 || diverted != 0 {
					t.Error("normal journey challenged or diverted")
				}
				if !heldOut {
					old, ok := previous.Impacted[tc.name]
					t.Logf("previous impacted=%d/%d; change=%+d", old, previous.NormalTrials, impacted-old)
					if !ok || impacted > old {
						t.Error("missing baseline or increased normal-user impact")
					}
				}
				return
			}
			t.Logf("recall=%d/%d (%.2f%%) challenged=%d; post-isolation origin calls=%d/%d, writes reaching origin=%d/%d", diverted, n, 100*float64(diverted)/float64(n), challenged, leaks, post, writeLeaks, writes)
			if diverted*100 < 95*n {
				t.Error("family recall below 95%")
			}
			if leaks != 0 || writeLeaks != 0 || writes == 0 || writes < diverted {
				t.Error("expected isolated writes and zero origin calls")
			}
			if !heldOut {
				old, ok := previous.Diverted[tc.name]
				t.Logf("previous diverted=%d/%d; change=%+d", old, previous.AttackTrials, diverted-old)
				if !ok || diverted < old {
					t.Error("missing baseline or recall regression")
				}
				families++
				totalPost += post
				totalLeaks += leaks
				totalWrites += writes
				totalWriteLeaks += writeLeaks
			}
		})
	}
	// A filtered subtest run may intentionally exercise only one family.
	if families == len(previous.Diverted) {
		t.Logf("Historical suite: follow-ups=%d (previous %d), origin calls=%d (previous %d), writes reaching origin=%d/%d", totalPost, previous.Followups, totalLeaks, previous.OriginCalls, totalWriteLeaks, totalWrites)
		if totalPost < previous.Followups || totalLeaks > previous.OriginCalls {
			t.Error("post-isolation coverage or leakage regressed")
		}
	}
}

func TestValidationHeldOutNAT(t *testing.T) {
	q := newQuarantineFixture(t)
	human, _ := cookiejar.New(nil)
	bot, _ := cookiejar.New(nil)
	var isolated bool
	var humans, writes int
	for _, step := range []struct {
		jar          *cookiejar.Jar
		method, path string
	}{
		{human, "GET", "/guides/start"},
		{bot, "GET", "/openapi.json"},
		{bot, "GET", "/.env"},
		{human, "GET", "/products/41"},
		{bot, "GET", "/dump.sql"},
		{bot, "GET", "/.git/config"},
		{human, "POST", "/cart"},
		{bot, "POST", "/cart"},
		{human, "GET", "/checkout"},
	} {
		r := httptest.NewRequest(step.method, "https://shop.test"+step.path, nil)
		r.RemoteAddr = "192.0.2.19:5100"
		r.Header.Set("User-Agent", "Mozilla/5.0 Firefox/134.0")
		if step.jar == bot {
			r.RemoteAddr = "192.0.2.19:5101"
			r.Header.Set("User-Agent", "AuditWorker/2")
		}
		for _, c := range step.jar.Cookies(r.URL) {
			r.AddCookie(c)
		}
		before := q.hits.Load()
		w, e := q.send(t, r)
		step.jar.SetCookies(r.URL, w.Result().Cookies())
		hits := q.hits.Load() - before
		if step.jar == human {
			humans++
			if e.State != "observe" || hits != 1 || w.Code != 200 {
				t.Fatalf("NAT human %s: state=%s origin=%d status=%d", step.path, e.State, hits, w.Code)
			}
			continue
		}
		if step.method == "POST" {
			if !isolated {
				t.Fatal("NAT bot was not diverted before write")
			}
			writes++
		}
		isolated = isolated || e.State == "decoy" || e.State == "burn"
		if (isolated || e.State == "challenge") && hits != 0 {
			t.Fatalf("NAT bot reached origin: %s %s", step.method, step.path)
		}
	}
	if writes == 0 {
		t.Fatal("missing NAT isolation write")
	}
	t.Logf("Shared NAT: human challenged/diverted=0/%d requests; bot diverted=1/1; isolated writes reaching origin=0/%d", humans, writes)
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
