package games

import (
	"strings"
	"testing"
)

func TestTurkishGameCopy(t *testing.T) {
	const seed = "000102030405060708090a0b"
	if strings.Contains(Maintenance, "Vault synchronization") || !strings.Contains(Maintenance, "Kasa eşitleme sürüyor.") {
		t.Fatalf("maintenance message not translated: %s", Maintenance)
	}
	body := Render(Frame{Level: 1, Theme: "admin", Outcome: "clue", Action: "read", Extra: true, Hint: true}, seed, "marker")
	for _, want := range []string{
		"Erişim Seviyesi", "sektör", "İpucunu okuyun", "Kayıp ve Bulundu",
		"Askıdaki tam anahtar etiketini", "sembolünün altından getirin", "İpucu",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("game copy missing %q: %s", want, body)
		}
	}
	for _, old := range []string{"Access Level", "sector", "Read clue", "Lost and Found", "the ", "symbol"} {
		if strings.Contains(body, old) {
			t.Fatalf("game copy still contains %q: %s", old, body)
		}
	}
	if !strings.Contains(Puzzle(seed, "cloud", 2).Task, "ekleyin") ||
		!strings.Contains(Puzzle(seed, "cloud", 3).Task, "son eki") ||
		!strings.Contains(Puzzle(seed, "cloud", 4).Task, "en düşük rozeti") {
		t.Fatal("puzzle instructions not translated")
	}
	for _, want := range []string{"Önceden açılmıştı", "Konsol açıldı", "İpucunu tekrar okuyup"} {
		frame := Frame{Level: 1, Theme: "api", Outcome: "solved", Action: "revalidate"}
		if want == "İpucunu tekrar okuyup" {
			frame.Outcome, frame.Action = "retry", "submit"
		}
		if !strings.Contains(Render(frame, seed, "marker"), want) {
			t.Fatalf("game state copy missing %q", want)
		}
	}
}
