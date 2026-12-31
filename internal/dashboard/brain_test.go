package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/llm"
)

func TestDisableRequiresManagementAndPersists(t *testing.T) {
	cfg := llm.Defaults()
	cfg.Enabled = true
	cfg.Provider = "local"
	cfg.Model = "fixture"
	dir := t.TempDir()
	t.Setenv(cfg.APIKeyEnv, "private-provider-token")
	b := llm.New(dir, cfg, nil)
	defer b.Close()
	request := func(manage bool, origin string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://localhost:9090/llm/disable", nil)
		r.Header.Set("Origin", origin)
		WithBrain(http.NotFoundHandler(), b, manage).ServeHTTP(w, r)
		return w.Code
	}
	if request(false, "http://localhost:9090") != 403 || request(true, "https://other.invalid") != 403 || !b.Status().Enabled {
		t.Fatal("unexpected disable")
	}
	if request(true, "http://localhost:9090") != 204 || b.Status().Enabled {
		t.Fatal("disable failed")
	}
	next := llm.New(dir, cfg, nil)
	defer next.Close()
	if next.Status().Enabled || !strings.Contains(next.Status().State, "disabled") {
		t.Fatal("disabled setting did not survive restart")
	}
}
