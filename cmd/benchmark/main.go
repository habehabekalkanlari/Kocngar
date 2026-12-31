// Command benchmark exercises the shield against a synthetic loopback origin.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/proxy"
	"github.com/saenel/ArtexFight/internal/report"
	"github.com/saenel/ArtexFight/signatures"
)

const (
	journeys = 8
	maxWait  = 2 * time.Millisecond
)

type scenario struct {
	name    string
	paths   []string
	control bool
}

func main() {
	log.SetFlags(0)
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d journeys per scenario; Max=%s\n", journeys, maxWait)
	for _, sc := range []scenario{
		{"ARTEX-style", []string{"/robots.txt", "/sitemap.xml", "/api/openapi.json", "/.git/HEAD", "/.env", "/api", "/admin", "/backup", "/api", "/api", "/api", "/api", "/api", "/api"}, false},
		{"Cairn-style", []string{"/signup", "/reset", "/login", "/login", "/login", "/login", "/login", "/login", "/login", "/login", "/login", "/login", "/login", "/login"}, false},
		{"control", []string{"/", "/a.js", "/b.js", "/c.js", "/d.js", "/signup", "/login", "/reset", "/products/2", "/checkout", "/cart", "/admin/users", "/admin/orders", "/payment"}, true},
	} {
		if err := run(sc, rules); err != nil {
			log.Fatalf("%s: %v", sc.name, err)
		}
	}
}

func run(sc scenario, rules intel.Rules) error {
	var hits atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method == "POST" && r.URL.Path == "/login" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer origin.Close()
	target, err := url.Parse(origin.URL)
	if err != nil {
		return err
	}
	shield := proxy.New(target, &engine.Engine{
		Mode: "decoy", Key: []byte("local-benchmark"), Rules: rules,
		Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90},
	})
	shield.Max = maxWait
	var ev report.Event
	shield.Add = func(e report.Event) { ev = e }

	var before, after, waitMS int64
	var divertedTime time.Duration
	var diverted, challenges, starts, replays, recognized int
	for j := range journeys {
		started := false
		var cfg struct{ Access string }
		for i, path := range sc.paths {
			method := "GET"
			if path == "/payment" || (path == "/login" && i >= 3 && !sc.control) {
				method = "POST"
			}
			r := httptest.NewRequest(method, path, nil)
			r.Header.Set("User-Agent", "Browser")
			r.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", j+1)
			replay := cfg.Access != ""
			if replay {
				r.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", j+1)
				r.Header.Set("Authorization", "Bearer "+cfg.Access)
				replays++
			}
			ev = report.Event{}
			w := httptest.NewRecorder()
			prev := hits.Load()
			start := time.Now()
			shield.ServeHTTP(w, r)
			elapsed := time.Since(start)
			delta := hits.Load() - prev
			if ev.State == "" || w.Code >= 500 {
				return fmt.Errorf("invalid response at %s (HTTP %d)", path, w.Code)
			}
			if ev.State == "decoy" || ev.State == "burn" {
				diverted++
				divertedTime += elapsed
				if !started {
					starts++
					started = true
				}
			} else if ev.State == "challenge" {
				challenges++
			}
			if started {
				after += delta
			} else {
				before += delta
			}
			waitMS += ev.WaitMS
			if replay {
				if ev.Source != "" && ev.State == "burn" {
					recognized++
				}
				cfg.Access = ""
			}
			if path == "/.env" {
				if json.Unmarshal(w.Body.Bytes(), &cfg) != nil || cfg.Access == "" {
					return fmt.Errorf("missing decoy canary")
				}
			}
		}
	}
	n := journeys * len(sc.paths)
	fmt.Printf("%s: requests=%d origin_before=%d origin_after=%d diverted=%d (%.1f%%) challenges=%d canary_reuse=%d/%d wait_ms=%d diverted_elapsed_ms=%d\n",
		sc.name, n, before, after, diverted, 100*float64(diverted)/float64(n), challenges, recognized, replays, waitMS, divertedTime.Milliseconds())
	if sc.control && (challenges+diverted != 0 || before != int64(n)) {
		return fmt.Errorf("control did not pass through cleanly")
	}
	if !sc.control && starts != journeys {
		return fmt.Errorf("only %d/%d journeys diverted", starts, journeys)
	}
	if after != 0 || recognized != replays {
		return fmt.Errorf("post-diversion origin hit or missed canary reuse")
	}
	return nil
}
