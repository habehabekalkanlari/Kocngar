package dashboard

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestBrandedDashboardTitle(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	defer l.Close()
	h := New(l, nil, map[string]string{"mode": "observe"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	body := w.Body.String()
	for _, want := range []string{"<title>Koçngar / Watch</title>", "<b>Koçngar</b>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in dashboard", want)
		}
	}
	for _, old := range []string{"ArtexFight", "ARTEX / FIGHT"} {
		if strings.Contains(body, old) {
			t.Fatalf("old brand %q still in dashboard", old)
		}
	}
}
