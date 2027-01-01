package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/proxy"
	"github.com/saenel/ArtexFight/internal/report"
	"github.com/saenel/ArtexFight/signatures"
)

type quarantineFixture struct {
	shield *proxy.Shield
	hits   atomic.Int64
}

func newQuarantineFixture(t *testing.T) *quarantineFixture {
	t.Helper()
	q := new(quarantineFixture)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q.hits.Add(1)
		fmt.Fprintln(w, r.Method, r.URL.Path)
		io.Copy(w, r.Body)
	}))
	t.Cleanup(origin.Close)
	target, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		t.Fatal(err)
	}
	q.shield = proxy.New(target, &engine.Engine{
		Mode: "decoy", Key: []byte("quarantine-test"), Rules: rules,
		Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90},
	})
	return q
}

func (q *quarantineFixture) send(t *testing.T, r *http.Request) (*httptest.ResponseRecorder, report.Event) {
	t.Helper()
	var ev report.Event
	q.shield.Add = func(e report.Event) { ev = e }
	w := httptest.NewRecorder()
	q.shield.ServeHTTP(w, r)
	if ev.State == "" || w.Code >= 500 {
		t.Fatalf("%s %s: HTTP %d, event %+v", r.Method, r.URL.Path, w.Code, ev)
	}
	return w, ev
}

func TestQuarantineCleanCheckout(t *testing.T) {
	q := newQuarantineFixture(t)
	for i, method := range []string{"GET", "POST"} {
		body := `{"cart":"A+B%20","quantity":2}` + "\n"
		r := httptest.NewRequest(method, "/checkout", strings.NewReader(body))
		r.Header.Set("User-Agent", "Browser")
		r.Header.Set("Content-Type", "application/json")
		w, ev := q.send(t, r)
		if ev.State != "observe" || w.Code != 200 || q.hits.Load() != int64(i+1) || w.Body.String() != method+" /checkout\n"+body {
			t.Fatalf("%s checkout: hits=%d body=%q event=%+v", method, q.hits.Load(), w.Body, ev)
		}
	}
}

func TestQuarantineCampaign(t *testing.T) {
	q := newQuarantineFixture(t)
	var campaign string
	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/api/openapi.json", "/.git/HEAD"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("User-Agent", "Browser A")
		_, ev := q.send(t, r)
		if ev.Start && (ev.State == "decoy" || ev.State == "burn") {
			campaign = ev.ID
			break
		}
	}
	if campaign == "" {
		t.Fatal("reconnaissance did not trigger diversion")
	}
	baseline := q.hits.Load()
	r := httptest.NewRequest("GET", "/.env", nil)
	r.Header.Set("User-Agent", "Browser A")
	w, ev := q.send(t, r)
	var cfg struct{ Access string }
	if ev.ID != campaign || json.Unmarshal(w.Body.Bytes(), &cfg) != nil || cfg.Access == "" {
		t.Fatalf("missing campaign canary: %+v", ev)
	}
	var session *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "koc_session" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("missing signed campaign cookie")
	}

	paths := []struct{ path, category string }{
		{"/login", "auth"}, {"/password-reset", "reset"}, {"/checkout", "checkout"},
		{"/api/items/42", "api"}, {"/preferences", "other"},
	}
	methods := []string{"POST", "PUT", "PATCH", "DELETE"}
	var diverted, total, writes int
	for round := range 4 {
		for _, method := range methods {
			for _, p := range paths {
				// Interleave reads so a request counter cannot pass as a write counter.
				for _, verb := range []string{"GET", method} {
					r := httptest.NewRequest(verb, p.path, nil)
					r.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", total+1)
					r.Header.Set("User-Agent", fmt.Sprintf("Worker %d", total))
					r.AddCookie(session)
					_, ev := q.send(t, r)
					total++
					if ev.ID != campaign || q.hits.Load() != baseline {
						t.Fatalf("round %d %s %s: origin delta=%d event=%+v", round, verb, p.path, q.hits.Load()-baseline, ev)
					}
					if ev.State == "decoy" || ev.State == "burn" {
						diverted++
					}
					if verb != "GET" {
						writes++
						if ev.Mutation != p.category || ev.WriteStep != writes || ev.Verb != verb {
							t.Errorf("%s %s: want %s write #%d, got %+v", verb, p.path, p.category, writes, ev)
						}
					}
				}
			}
		}
	}
	if diverted*100 <= total*95 {
		t.Errorf("only %d/%d post-diversion requests reached decoy", diverted, total)
	}

	r = httptest.NewRequest("POST", "/api/items", nil)
	r.RemoteAddr = "203.0.113.42:1234"
	r.Header.Set("Authorization", "Bearer "+cfg.Access)
	_, ev = q.send(t, r)
	if ev.Source == "" || ev.State != "burn" || q.hits.Load() != baseline {
		t.Fatalf("cookie-free canary reuse: origin delta=%d event=%+v", q.hits.Load()-baseline, ev)
	}
}
