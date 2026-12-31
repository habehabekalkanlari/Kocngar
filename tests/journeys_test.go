package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/report"
)

type journeyStep struct {
	Client, Method, Path, From, Body string
	Cookie, Set, Location            string
	Status                           int
}

func TestSyntheticJourneys(t *testing.T) {
	f, err := os.Open("fixtures/synthetic-journeys.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var suite struct {
		Source   string
		Journeys map[string][]journeyStep
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&suite); err != nil {
		t.Fatal(err)
	}
	if len(suite.Journeys) == 0 {
		t.Fatal("empty fixture suite")
	}
	for name, steps := range suite.Journeys {
		t.Run(name, func(t *testing.T) {
			if len(steps) == 0 {
				t.Fatal("empty journey")
			}
			s, _ := setup(t)
			const site = "https://shop.example.test"
			agents := map[string]string{
				"":          "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36",
				"colleague": "Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0",
			}
			jars := map[string]*cookiejar.Jar{}
			for i, step := range steps {
				ua := agents[step.Client]
				if ua == "" || step.Method == "" || !strings.HasPrefix(step.Path, "/") {
					t.Fatalf("invalid request at step %d", i+1)
				}
				jar := jars[step.Client]
				if jar == nil {
					jar, _ = cookiejar.New(nil)
					jars[step.Client] = jar
				}
				r := httptest.NewRequest(step.Method, site+step.Path, strings.NewReader(step.Body))
				r.RemoteAddr = "192.0.2.10:54321"
				r.Header.Set("User-Agent", ua)
				r.Header.Set("Accept-Language", "en-US,en;q=0.9")
				if step.From != "" {
					r.Header.Set("Referer", site+step.From)
				}
				if step.Body != "" {
					r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				}
				for _, c := range jar.Cookies(r.URL) {
					r.AddCookie(c)
				}

				var event report.Event
				s.Add = func(e report.Event) { event = e }
				calls := 0
				s.Origin = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					calls++
					body, err := io.ReadAll(req.Body)
					if err != nil || req.Method != step.Method || req.URL.RequestURI() != step.Path || string(body) != step.Body {
						t.Fatalf("step %d: changed origin request: %s %s %q (%v)", i+1, req.Method, req.URL, body, err)
					}
					want := ""
					if step.Cookie != "" {
						want = "app=" + step.Cookie
					}
					if got := req.Header.Get("Cookie"); got != want {
						t.Fatalf("%s: origin cookie %q, want %q", step.Path, got, want)
					}
					if step.Set != "" {
						http.SetCookie(w, &http.Cookie{Name: "app", Value: step.Set, Path: "/", Secure: true, HttpOnly: true})
					}
					if step.Location != "" {
						w.Header().Set("Location", step.Location)
					}
					w.WriteHeader(step.Status)
				})
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				res := w.Result()
				res.Body.Close()
				if calls != 1 || event.State != "observe" || event.Status != step.Status || res.StatusCode != step.Status ||
					res.Header.Get("Location") != step.Location || res.Header.Get("Retry-After") != "" {
					t.Fatalf("step %d %s %s: origin calls=%d status=%d want=%d headers=%v event=%+v", i+1, step.Method, step.Path, calls, res.StatusCode, step.Status, res.Header, event)
				}
				jar.SetCookies(r.URL, res.Cookies())
			}
		})
	}
}
