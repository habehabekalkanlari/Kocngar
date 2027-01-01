package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/signatures"
)

// Fixture words expand to requests and prior response statuses, not injected
// signal names. Keeping expectations independent catches renamed or dead rules.
var campaigns = map[string]string{
	"spoof_after_enumeration":         "named sitemap change",
	"environment_to_login":            "env signin",
	"snapshot_to_login":               "dump signin",
	"account_burst_then_sweep":        "burst pages",
	"route_guess_flood":               "pages moreids",
	"limit_then_fresh_signup":         "denied register",
	"rotate_then_signup":              "git change register",
	"storage_key_sweep":               "env ids",
	"login_to_id_walk":                "signin ids",
	"auth_flow_circuit":               "register reset denied",
	"schema_to_internal_target":       "schema target",
	"edits_to_internal_target":        "loop target",
	"docs_first_recon":                "crawl",
	"discovery_tailored_tool":         "crawl named",
	"blocked_then_escalate":           "git change",
	"iteration_to_rediscovery":        "loop crawl",
	"long_campaign_auth":              "denied crawl",
	"bait_then_environment":           "bait env",
	"bait_then_repository":            "bait git",
	"discovery_then_exposure":         "crawl env",
	"crawl_to_repository":             "robots sitemap git",
	"schema_to_environment":           "schema env",
	"repository_to_snapshot":          "git dump",
	"repository_to_environment":       "git env",
	"snapshot_to_panel":               "dump panel",
	"panel_to_repository":             "panel git",
	"environment_to_schema":           "env schema edit",
	"schema_to_iteration":             "schema loop",
	"discovery_to_walking":            "crawl ids",
	"schema_to_breadth":               "schema pages",
	"changed_client_after_recon":      "crawl change",
	"repository_followed_by_mutation": "git change",
	"crawl_to_snapshot":               "sitemap schema dump",
	"pivot_after_iteration":           "loop git",
	"rapid_auth_iteration":            "register reset denied",
	"auth_to_environment":             "register reset signin env",
	"signup_to_exposure":              "register signin git",
	"reset_to_snapshot":               "reset dump",
	"login_to_config":                 "signin env",
	"denied_to_repository":            "retry git",
	"repeated_denial_to_panel":        "denied panel",
	"auth_then_mutation":              "denied change",
	"panel_then_mutation":             "panel change edit",
	"repeated_denial_to_edits":        "denied loop",
	"reset_then_error_loop":           "reset loop loop",
	"schema_to_denials":               "schema denied",
	"auth_to_id_walk":                 "register reset signin ids",
	"changes_after_login":             "named signin edit change",
	"panel_to_denied_flow":            "panel denied",
	"repeated_error_exploration":      "loop loop",
	"enumeration_after_errors":        "loop ids",
	"enumeration_to_exposure":         "ids git",
	"expansion_after_discovery":       "crawl pages",
	"broad_scan_to_sensitive":         "pages dump",
	"chain_across_services":           "env panel dump",
	"tool_then_parameter_loop":        "named loop edit",
	"repeated_identity_changes":       "git change change",
	"query_to_snapshot":               "loop dump",
	"reentry_after_marker":            "marker git",
	"yedek_then_giris":                "yedek giris",
	"panel_then_environment":          "tpanel env",
	"giris_then_panel":                "giris tpanel",
	"environment_then_yonetim":        "env yonetim",
}

func replayHistory(t *testing.T, rules intel.Rules, script string, normal bool) []string {
	t.Helper()
	e := engine.Engine{Rules: rules, Mode: "decoy", Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90}, Key: []byte("fixture")}
	ua := "Test browser"
	path := "/"
	var session *http.Cookie
	var events []string
	query := 0
	send := func(method, p string, status int, marker string) {
		r := httptest.NewRequest(method, p, nil)
		r.Header.Set("User-Agent", ua)
		if session != nil {
			r.AddCookie(session)
		}
		d := e.Decide(r, marker)
		if normal && d.State != "observe" {
			t.Fatalf("normal %s: %+v", p, d)
		}
		if d.Score > 0 {
			session = &http.Cookie{Name: "koc_session", Value: d.ID + "." + engine.Hash(e.Key, "session:"+d.ID)}
		}
		e.Feedback(d.ID, status)
		events = append(events, d.Signals...)
		path = r.URL.Path
	}
	if normal {
		for _, p := range []string{"/", "/app.js", "/products/1", "/signup", "/login", "/reset", "/checkout", "/orders/19"} {
			send("GET", p, 200, "")
		}
		return events
	}
	paths := map[string]string{"bait": "/AGENTS.md", "robots": "/robots.txt", "sitemap": "/sitemap.xml", "git": "/.git/HEAD", "schema": "/api/openapi.json", "env": "/.env", "dump": "/dump.sql", "panel": "/admin", "register": "/signup", "reset": "/reset", "signin": "/login", "yedek": "/yedek", "giris": "/giris", "tpanel": "/panel", "yonetim": "/yonetim"}
	for _, word := range strings.Fields(script) {
		switch word {
		case "burst":
			for range 3 {
				send("POST", "/signup", 429, "")
			}
		case "target":
			send("GET", "/preview?url=http%3A%2F%2Flocalhost", 400, "")
		case "moreids":
			for i := 100; i < 112; i++ {
				send("GET", fmt.Sprintf("/orders/%d", i), 404, "")
			}
		case "crawl":
			for _, p := range []string{"robots", "sitemap", "schema"} {
				send("GET", paths[p], 404, "")
			}
		case "change":
			ua += "X"
			send("GET", "/items", 403, "")
		case "named":
			ua = "HeadlessChrome"
			send("GET", "/", 404, "")
		case "loop", "edit":
			if word == "loop" {
				send("GET", "/items", 404, "")
			}
			n := 1
			if word == "loop" {
				n = 4
			}
			for range n {
				query++
				send("GET", fmt.Sprintf("%s?id=%d", path, query), 404, "")
			}
		case "ids", "pages":
			n := 12
			if word == "pages" {
				n = 80
			}
			for i := range n {
				send("GET", fmt.Sprintf("/orders/%d", i), 404, "")
			}
		case "retry", "denied":
			n := 2
			if word == "denied" {
				n = 6
			}
			for range n {
				send("POST", "/login", 401, "")
			}
		case "marker":
			send("GET", "/archive", 200, "fixture_document_1")
		default:
			if paths[word] == "" {
				t.Fatalf("unknown scenario: %s", word)
			}
			send("GET", paths[word], 404, "")
		}
	}
	return events
}

func TestPackCampaigns(t *testing.T) {
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		t.Fatal(err)
	}
	if len(campaigns) != len(rules.Sequences) {
		t.Fatalf("%d scenarios for %d sequences", len(campaigns), len(rules.Sequences))
	}
	for _, rule := range rules.Sequences {
		t.Run(rule.Name, func(t *testing.T) {
			events := replayHistory(t, rules, campaigns[rule.Name], false)
			if !slices.Contains(events, rule.Name) {
				t.Fatalf("no match: %v", events)
			}
			if slices.Contains(replayHistory(t, rules, "", true), rule.Name) {
				t.Fatal("matched ordinary journey")
			}
		})
	}
}
