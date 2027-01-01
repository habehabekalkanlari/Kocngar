package dashboard

import (
	"encoding/json"
	"github.com/saenel/ArtexFight/internal/llm"
	"net/http"
)

// Called inside the owner authentication boundary; no API for enabling a
// provider, changing a model, supplying arbitrary prompts or reading keys.
func WithBrain(ui http.Handler, b *llm.Brain, authenticated bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/llm":
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != "GET" {
				http.Error(w, "yönteme izin verilmiyor", 405)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(struct {
				llm.Status
				CanDisable bool
			}{b.Status(), authenticated})
		case "/llm/disable":
			origin := r.Header.Get("Origin")
			if !authenticated || r.Method != "POST" || origin != "http://"+r.Host && origin != "https://"+r.Host {
				http.Error(w, "yönetim girişi ve aynı kaynak gerekli", 403)
				return
			}
			if b.Disable() != nil {
				http.Error(w, "Yalnızca bellekte devre dışı bırakıldı. Yeniden başlatmadan önce llm.enabled ayarını kapatın.", 500)
				return
			}
			w.WriteHeader(204)
		default:
			ui.ServeHTTP(w, r)
		}
	})
}
