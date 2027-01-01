package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestDashboardCoverageSection(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	l.SetSignatures(intel.Rules{
		Paths:     []string{"/.env", "/dead"},
		Sequences: []intel.Sequence{{Name: "dead_seq"}},
	})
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
	if weekly.Coverage.HasData {
		t.Fatalf("empty log has data: %+v", weekly.Coverage)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	body := w.Body.String()
	for _, want := range []string{
		"Kapsama", "<details", "Hiç ateşlenmeyenler", "En çok ateşlenenler",
		"İmzasız yakalananlar", "Ortalama tespit süresi", "Henüz veri yok", "s.Coverage",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing coverage piece %q", want)
		}
	}
	if strings.Contains(body, `id=coverage open`) {
		t.Fatal("coverage details must start closed")
	}
}

func TestReadExposesCoverageData(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	l.SetSignatures(intel.Rules{
		Paths:     []string{"/.env", "/dead"},
		Sequences: []intel.Sequence{{Name: "dead_seq"}},
	})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id, path string, at time.Time, signals ...string) {
		e := report.Event{At: at, Path: path}
		e.ID, e.Step, e.State, e.Route, e.Signals = id, 1, "decoy", "other", signals
		l.Add(e)
	}
	add("abc", "/orders/123", base)
	add("abc", "/orders/456", base.Add(time.Second), "sensitive")
	add("abc", "/.env/private", base.Add(2*time.Second), "sensitive")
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
	c := weekly.Coverage
	if !c.HasData || len(c.DeadSignatures) != 2 || len(c.TopSignatures) != 1 ||
		len(c.UnmatchedPaths) != 1 || c.DetectionCount != 1 {
		t.Fatalf("coverage = %+v", c)
	}
}
