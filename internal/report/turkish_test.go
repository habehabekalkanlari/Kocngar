package report

import (
	"strings"
	"testing"
	"time"
)

func TestTurkishReportCopy(t *testing.T) {
	e := Event{At: time.Unix(0, 0).UTC()}
	e.Method, e.Route, e.State, e.Signals = "GET", "other", "decoy", []string{"sensitive"}
	var out strings.Builder
	Describe(&out, Summary{
		Campaigns: map[string]*Totals{
			"abc": {Requests: 2, Diverted: 1, Origin: 1, Canaries: 1, AfterDetection: 1, AlertsConfigured: true},
		},
		Signals: map[string]int{"sensitive": 1},
	}, []Event{e})
	text := out.String()
	for _, want := range []string{
		"Koçngar | son 7 gün | Kampanyalar: 1",
		"1 / 2 gözlemlenen istek saptırıldı (50%)",
		"Gerçek siteye gönderilen: 1 (tespitten sonra 1)",
		"Kanarya isabeti: 1",
		"Toplam bekleme:",
		"Gölge yazma: 0",
		"Bekleme istekler boyunca toplanır",
		"tespit",
		"En sık sinyaller: sensitive (1)",
		"Kampanya abc:",
		"Uyarı aktarımı onayı kaydedilmedi",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
	for _, old := range []string{
		"last 7 days", "Campaigns:", "observed requests diverted", "Sent to origin:",
		"Canary hits:", "Combined wait:", "Shadow writes:", "Wait is summed",
		"Most frequent signals:", "Campaign abc:",
	} {
		if strings.Contains(text, old) {
			t.Fatalf("report still contains English %q:\n%s", old, text)
		}
	}
	// Event lines keep technical fields untouched.
	for _, technical := range []string{"GET other", "score=0", "signals=[sensitive]"} {
		if !strings.Contains(text, technical) {
			t.Fatalf("report lost technical field %q:\n%s", technical, text)
		}
	}
}

func TestTurkishGameReport(t *testing.T) {
	stats := &GameStats{ByKind: map[string]*GameCounts{}}
	stats.Requests, stats.Attempts, stats.Solved, stats.MaxLevel = 2, 1, 1, 3
	stats.Stops = map[string]int{"levels": 1}
	var out strings.Builder
	stats.describe(&out)
	for _, want := range []string{"Sonsuz Oyunlar: 2 istek, 1 deneme, 1 çözüldü", "en yüksek seviye 3", "İlkten sona süre:", "Toplam bekleme:", "Gözlenen araçlar:", "Sonuçlar:", "Bütçe durmaları:"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("game report missing %q: %s", want, out.String())
		}
	}
}

func TestUntrustedAdvisoryTurkish(t *testing.T) {
	var out strings.Builder
	Describe(&out, Summary{Campaigns: map[string]*Totals{
		"abc": {Requests: 1, Diverted: 1, Delayed: 1, AISummary: "note"},
	}}, nil)
	for _, want := range []string{"Güvenilmeyen yapay zeka danışmanlığı", "Kesin deterministik metrikler", "Geciktirilen istek: 1"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("advisory report missing %q: %s", want, out.String())
		}
	}
}
