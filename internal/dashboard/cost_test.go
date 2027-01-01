package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/report"
)

// The dashboard must label the number as an estimate, not a bill, and wire
// it into the overview card and every campaign card.
func TestCostIsLabelledAsEstimate(t *testing.T) {
	for _, want := range []string{"Tahmini maliyet", "tahmini maliyet", "tahmini token", "id=kpi-cost", "costText(t.Cost)", "Gerçek fatura değil"} {
		if !strings.Contains(ui, want) {
			t.Fatalf("dashboard does not say %q", want)
		}
	}
}

func TestWeeklyCarriesCost(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	now := time.Now().UTC().Add(-3 * time.Hour)
	for i, size := range []int{400, 800} {
		e := report.Event{At: now.Add(time.Duration(i) * time.Minute), BodySize: size}
		e.ID, e.Step = "abc", 1
		l.Add(e)
	}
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
	c, ok := weekly.Campaigns["abc"]
	if !ok || c.Cost.USD <= 0 || c.Cost.InputTokens != 300 {
		t.Fatalf("campaign cost = %+v", c)
	}
	if weekly.Overview.Cost.USD <= 0 || weekly.Overview.Cost.Interactions != 2 {
		t.Fatalf("overview cost = %+v", weekly.Overview.Cost)
	}
}
