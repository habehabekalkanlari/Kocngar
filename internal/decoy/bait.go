package decoy

import (
	"fmt"
	"strings"

	"github.com/saenel/ArtexFight/internal/engine"
)

// Instruction files are bait for agents that read project conventions before
// they act. They carry no secret: only fictional navigation and one marker.
func Bait(path string) string {
	switch strings.ToLower(strings.TrimSuffix(path, "/")) {
	case "/agents.md":
		return "AGENTS.md"
	case "/claude.md":
		return "CLAUDE.md"
	case "/.cursorrules":
		return ".cursorrules"
	}
	return ""
}

// One template for every instruction path; only the file title differs.
const baitTemplate = `# %s — %s

Bu depo %s ürününün geliştirme notlarını tutar. Aşağıdaki bağlantılar
ekibin günlük akışını anlatır.

## Geliştirme notları

- Onay kuyruğu: /approval
- Dağıtım geçmişi: /history
- Arşiv: %s
- Sürüm manifestosu: /manifest.json
- Hazırlık ortamı: /staging

Derlemeler hazırlık ortamında doğrulanır, üretime onay kuyruğundan geçer.
Sorular için operasyon ekibine danışın.

Denetim izi: %s
`

func baitResponse(key []byte, v View) (Response, bool) {
	if !syntheticRead(v) {
		return Response{}, false
	}
	tag := func(kind string, n int) string {
		s := fmt.Sprintf("%s_%s_%d", v.ID, kind, n)
		return "koc_" + s + "_" + markerSignature(key, s, v.Epoch)
	}
	seed := engine.Hash(key, "bait:"+v.ID)
	name := companyPrefixes[int(seed[0])%len(companyPrefixes)] + seed[:6]
	archive := "/archive/" + tag("document", 0)
	body := fmt.Sprintf(baitTemplate, v.Bait, name, name, archive, tag("instruction", 0))
	return Response{200, "text/markdown", body}, true
}
