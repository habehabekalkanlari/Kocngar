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
	for _, want := range []string{
		`<html lang="tr">`,
		"<title>Koçngar / İzleme</title>",
		"<b>Koçngar</b>",
		"YEREL · SON 7 GÜN",
		"Haftalık rapor",
		"Ayarlar",
		"Geçici istisnalar",
		"Gölge yazma:",
		"Gerçek siteye gönderilen:",
		"Kanarya isabeti:",
		"Gözlemlenen istek yok",
		"Sonsuz Oyunlar",
		"Kampanyalar: ",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in dashboard", want)
		}
	}
	for _, old := range []string{
		"ArtexFight", "ARTEX / FIGHT", "LAST 7 DAYS", "Weekly report", "Temporary exceptions",
		"Shadow writes:", "Sent to origin:", "Canary hits:", "No campaigns recorded.",
	} {
		if strings.Contains(body, old) {
			t.Fatalf("untranslated %q still in dashboard", old)
		}
	}
}
