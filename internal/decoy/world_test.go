package decoy

import (
	"encoding/json"
	"html"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
)

var testKey = []byte("world-test")

func TestFictionIsolationAndReplay(t *testing.T) {
	const note = `<script>alert("x")</script> & 'waiting'`
	v := view("/api/orders", 6)
	raw, err := json.Marshal(v)
	if err != nil || strings.Contains(string(raw), `"Fiction"`) || strings.Contains(string(raw), `"Mutation"`) ||
		strings.Contains(string(raw), `"Verb"`) || strings.Contains(string(raw), `"WriteStep"`) {
		t.Fatal("empty fiction changed legacy view")
	}
	for _, route := range []string{"repo", "admin", "approval", "staging", "history", "api", "manifest", "config", "backup", "archive"} {
		v.Route, v.Fiction = route, ""
		base := Render(testKey, v)
		v.Fiction = note
		got := Render(testKey, v)
		raw, err := json.Marshal(v)
		var replay View
		if err != nil || json.Unmarshal(raw, &replay) != nil || replay.Fiction != note || Render(testKey, replay) != got {
			t.Fatalf("%s: replay mismatch", route)
		}
		suffix := " — " + html.EscapeString(note)
		if got.Type == "application/json" {
			if !json.Valid([]byte(got.Body)) {
				t.Fatalf("%s: invalid JSON", route)
			}
			encoded, _ := json.Marshal(" — " + note)
			suffix = string(encoded[1 : len(encoded)-1])
			if !strings.Contains(got.Body, `"status":"dağıtılıyor`+suffix+`"`) {
				t.Fatalf("%s: missing deployment note", route)
			}
		}
		if strings.Contains(got.Body, "<script>") || !strings.Contains(got.Body, suffix) {
			t.Fatalf("%s: missing or unescaped note", route)
		}
		got.Body = strings.ReplaceAll(got.Body, suffix, "")
		if got != base {
			t.Fatalf("%s: note changed other response data", route)
		}
	}
}

func TestUnsafeFictionIgnored(t *testing.T) {
	token := document(t, view("/config.json", 6))["access"].(string)
	for _, route := range []string{"repo", "admin", "api"} {
		v := view("", 6)
		v.Route = route
		base := Render(testKey, v)
		for _, note := range []string{"\r\nconfig: /evil", "\x1b[31m", "\u2028", "\u202e", "\xff", strings.Repeat("x", 257), "https://example.invalid", token} {
			v.Fiction = note
			if Render(testKey, v) != base {
				t.Fatalf("%s: accepted unsafe note %q", route, note)
			}
		}
	}
}

func view(path string, step int) View {
	return View{Decision: engine.Decision{ID: engine.Hash(testKey, "one"), Route: engine.Route(path), Step: step}}
}

func document(t *testing.T, v View) object {
	t.Helper()
	r := Render(testKey, v)
	var data object
	if r.Code != 200 || r.Type != "application/json" || json.Unmarshal([]byte(r.Body), &data) != nil {
		t.Fatalf("%s: invalid response %d", v.Route, r.Code)
	}
	return data
}

func TestLinkedWorld(t *testing.T) {
	cfg := document(t, view("/.env", 2))
	stage := cfg["staging"].(object)
	manifest := document(t, view(stage["manifest"].(string), 3))
	staging := document(t, view(manifest["environment"].(string), 4))
	history := document(t, view(staging["history"].(string), 5))["changes"].([]any)
	repo := Render(testKey, view(manifest["repository"].(string), 6))
	for i, version := range []object{stage, {"version": cfg["release"], "revision": cfg["revision"]}} {
		change := history[i].(object)
		if change["version"] != version["version"] || change["revision"] != version["revision"] ||
			!strings.Contains(repo.Body, change["revision"].(string)) || !strings.Contains(repo.Body, change["version"].(string)) {
			t.Fatal("inconsistent release history")
		}
	}
	if cfg["release"] == stage["version"] || cfg["access"] != staging["token"] || cfg["service"] != manifest["service"] {
		t.Fatal("inconsistent configuration")
	}
	link := cfg["snapshot"].(string)
	if Source(testKey, link) != view("", 1).ID+"_document_0" {
		t.Fatal("missing snapshot marker")
	}
	backup := document(t, view(link, 7))["backup"].(object)
	api := document(t, view(backup["orders"].(string), 8))
	if api["snapshot"] != link || api["token"] != cfg["access"] || api["history"] == nil || cfg["history"] != nil {
		t.Fatal("broken snapshot or depth progression")
	}
}

func TestRotationAndMaintenance(t *testing.T) {
	v := view("/config.json", 10)
	old := document(t, v)
	source := Source(testKey, old["access"].(string))
	if source != v.ID+"_access_0" || old["maintenance"] == nil {
		t.Fatal("expected scheduled rotation")
	}
	for _, step := range []int{11, 22, 33} {
		if r := Render(testKey, view("/admin", step)); r.Code != 429 || !json.Valid([]byte(r.Body)) {
			t.Fatal(r)
		}
	}
	v.Step, v.Source = 12, source
	current := document(t, v)
	if current["service"] != old["service"] || Source(testKey, current["access"].(string)) != v.ID+"_access_1" ||
		current["deployment"].(object)["status"] != "inceleme gerekli" {
		t.Fatal("stale marker or rotation mismatch")
	}
	v.ID = engine.Hash(testKey, "two")
	if document(t, v)["service"] == old["service"] {
		t.Fatal("campaign overlap")
	}
}

func TestPagination(t *testing.T) {
	v := view("/api/orders", 1)
	first := document(t, v)
	rows := first["records"].([]any)
	if first["prev"] != nil || first["page_size"] != float64(len(rows)) ||
		first["total"] != float64(len(rows))*first["total_pages"].(float64) {
		t.Fatal("inconsistent page metadata")
	}
	for _, row := range rows {
		r := row.(object)
		if first["tenant_partners"].(object)[r["Tenant"].(string)] != r["Partner"] {
			t.Fatal("unlinked partner")
		}
	}
	if len(rows) != 24 || Source(testKey, rows[0].(object)["Email"].(string)) != v.ID+"_user_0" || first["next"] != "/api/orders?page=1" {
		t.Fatal("invalid first page")
	}
	v.Page = 1_000_000
	last := document(t, v)
	if last["next"] != nil || last["prev"] != "/api/orders?page=998" || last["records"].([]any)[0].(object)["Order"] == rows[0].(object)["Order"] {
		t.Fatal("pagination did not terminate")
	}
}

func TestThemeMarkers(t *testing.T) {
	v := view("/config.json", 1)
	seen := map[string]bool{}
	for _, theme := range []string{"backup", "api", "admin", "repo", "staging", "history", "approval", "manifest"} {
		v.Theme = theme
		for _, step := range []int{1, 12} {
			v.Step = step
			data := document(t, v)
			for _, field := range []string{"access", "snapshot"} {
				source := Source(testKey, data[field].(string))
				if !strings.HasPrefix(source, v.ID+"_") || seen[source] {
					t.Fatalf("%s step %d: invalid or repeated %s", theme, step, field)
				}
				seen[source] = true
			}
		}
	}
	if !seen[v.ID+"_access_0"] || !seen[v.ID+"_document_0"] {
		t.Fatal("legacy backup markers missing")
	}
}

func TestExactMarkerBoundary(t *testing.T) {
	v := view("/.env", 1)
	token := document(t, v)["access"].(string)
	for _, affix := range []string{"a", "F", "0", "_", "-", "é"} {
		if Source(testKey, token+affix) != "" || Source(testKey, affix+token) != "" {
			t.Fatal("accepted embedded marker", affix)
		}
	}
	if Source(testKey, strings.Replace(token, "_access_", "_apiaccess_", 1)) != "" ||
		Source(testKey, "Bearer "+token+"x; token="+token+"&page=1") != v.ID+"_access_0" {
		t.Fatal("marker verification failed")
	}
}

func TestCampaignStructureAndIsolation(t *testing.T) {
	v := view("/api", 6)
	const raw = "private-origin.example"
	v.Theme, v.Source, v.Affinity, v.Verb = raw, raw, raw, raw
	shapes := map[string]bool{}
	for i := 1; i <= 16; i++ {
		v.ID = raw + strings.Repeat("x", i)
		if strings.Contains(Render(testKey, v).Body, raw) {
			t.Fatal("input leaked")
		}
		for k := range document(t, v)["staging"].(object) {
			if k == "workers" || k == "cluster" || k == "slots" {
				shapes[k] = true
			}
		}
	}
	if len(shapes) < 2 {
		t.Fatal("campaigns share one structure")
	}
}

func TestAffinityAndReplay(t *testing.T) {
	v := view("/robots.txt", 5)
	v.Theme, v.Affinity = "api", "admin"
	if !strings.Contains(Render(testKey, v).Body, "Operasyonlar") {
		t.Fatal("fallback ignored dominant theme")
	}
	for _, route := range []string{"repo", "backup", "archive", "admin", "approval", "history", "manifest", "staging", "api"} {
		v.Route = route
		r := Render(testKey, v)
		if r != Render(testKey, v) || len(r.Body) > 8192 || strings.ContainsAny(r.Body, "\x00") ||
			strings.Contains(r.Body, "//") || strings.Contains(r.Body, "<script") || strings.Contains(r.Body, "<form") {
			t.Fatalf("unexpected output: %s", route)
		}
		if route == "admin" || route == "approval" {
			post := v
			post.Post = true
			if Render(testKey, post).Code != 403 {
				t.Fatal("approval not denied")
			}
		}
	}
}
