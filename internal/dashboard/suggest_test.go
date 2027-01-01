package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestDashboardSignatureDrafts(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id, path, phase string, at time.Time) {
		e := report.Event{At: at, Path: path, Phase: phase}
		e.ID, e.Step, e.State, e.Route = id, 1, "decoy", "other"
		l.Add(e)
	}
	add("abc", "/upload/avatar", report.PhaseExploit, base)
	add("plain", "/about", report.PhaseRecon, base)
	l.Close()
	h := New(l, nil, map[string]string{"mode": "observe"})

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/weekly", nil))
	var weekly struct {
		report.Summary
		Overview report.Overview
	}
	if err := json.Unmarshal(w.Body.Bytes(), &weekly); err != nil {
		t.Fatal(err)
	}
	if drafts := weekly.Campaigns["abc"].SignatureDrafts; len(drafts) != 1 || !strings.Contains(drafts[0].YAML, "/upload/avatar") {
		t.Fatalf("weekly drafts = %+v", drafts)
	}
	if drafts := weekly.Campaigns["plain"].SignatureDrafts; len(drafts) != 0 {
		t.Fatalf("plain campaign drafts = %+v", drafts)
	}
	if strings.Contains(w.Body.String(), `"SignatureDrafts":[]`) {
		t.Fatalf("empty drafts should be omitted: %s", w.Body.String())
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	body := w.Body.String()
	for _, want := range []string{"İmza önerileri", "SignatureDrafts", "<pre", "suggestion"} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing suggestion UI piece %q", want)
		}
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/report?id=abc", nil))
	if got := w.Body.String(); !strings.Contains(got, "İmza önerileri") || !strings.Contains(got, "/upload/avatar") {
		t.Fatalf("campaign detail missing suggestions: %s", got)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/report?id=plain", nil))
	if strings.Contains(w.Body.String(), "İmza önerileri") {
		t.Fatalf("section shown without suggestions: %s", w.Body.String())
	}
}
