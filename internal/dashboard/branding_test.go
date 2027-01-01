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
		"Gerçek siteye gönderilen:",
		"Kanarya isabeti:",
		"Gözlemlenen istek yok",
		"Sonsuz Oyunlar",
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

func TestDashboardSimplifiedLayout(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	defer l.Close()
	h := New(l, nil, map[string]string{"mode": "observe"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	body := w.Body.String()
	for _, want := range []string{
		"Saptırılan %",
		"Kampanya",
		"Kanarya teması",
		"Gölge yazma",
		"kpi-diverted",
		"kpi-campaigns",
		"kpi-canaries",
		"kpi-shadow",
		`id=signals`,
		`class=chips`,
		`<summary>Bu sayılar ne demek?</summary>`,
		`<summary>Zaman çizelgesi</summary>`,
		`<details id=games hidden><summary>Sonsuz Oyunlar</summary>`,
		`id=runtime`,
		`id=brain`,
		`id=disable`,
		`t.Diverted+'/'+t.Requests`,
		`fetch('/weekly')`,
		`fetch('/settings')`,
		`fetch('/llm')`,
		`fetch('/llm/disable'`,
		`/timeline?id=`,
		`#09141c`,
		`#10212c`,
		`#27404e`,
		`#def2ed`,
		`#51e7b1`,
		`#95b7c8`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("simplified dashboard missing %q", want)
		}
	}
	for _, old := range []string{
		`<pre id=signals`,
		`<pre id="signals"`,
		`<details open`,
		`http://`, `https://`,
	} {
		if strings.Contains(body, old) {
			t.Fatalf("simplified dashboard still contains %q", old)
		}
	}
}
