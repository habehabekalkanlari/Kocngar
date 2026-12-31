package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/saenel/ArtexFight/internal/dashboard"
	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestDashboardReplayFromJSONL(t *testing.T) {
	s, _ := setup(t)
	dir := t.TempDir()
	log := report.Open(dir, report.Alerts{})
	var last report.Event
	s.Add = func(e report.Event) {
		last = e
		log.Add(e)
	}
	request := func(peer, method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = peer
		r.Header.Set("User-Agent", "Browser")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	const a, b = "192.0.2.1:1234", "192.0.2.2:1234"
	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/api/openapi.json", "/.git/HEAD"} {
		request(a, "GET", path)
		request(b, "GET", path)
	}
	first := request(a, "GET", "/.env")
	idA := last.ID
	second := request(b, "GET", "/.env")
	idB := last.ID
	head := request(a, "HEAD", "/.env")
	log.Close()
	if idA == idB || first.Body.Len() == 0 || second.Body.Len() == 0 || first.Body.String() == second.Body.String() {
		t.Fatal("expected distinct synthetic replies for two campaigns")
	}
	if head.Body.Len() != 0 || last.ID != idA || !last.Head || last.Step == 0 {
		t.Fatal("expected a bodyless synthetic HEAD in the first campaign")
	}

	reader := report.Open(dir, report.Alerts{})
	defer reader.Close()
	_, eventsA := reader.Read(idA)
	_, eventsB := reader.Read(idB)
	n := len(eventsB) - 1
	if n < 0 || len(eventsA) != n+2 || eventsB[n].Step == 0 || eventsA[n].Step == 0 {
		t.Fatalf("unexpected persisted campaign timelines: A=%d B=%d", len(eventsA), len(eventsB))
	}
	replay := func(key []byte, id string, index, status int, want *httptest.ResponseRecorder) {
		t.Helper()
		target := fmt.Sprintf("http://localhost:8080/replay?id=%s&n=%d", id, index)
		w := httptest.NewRecorder()
		dashboard.New(reader, key, nil).ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code != status {
			t.Fatalf("%s: got HTTP %d, want %d", target, w.Code, status)
		}
		if want == nil {
			return
		}
		var got decoy.Response
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Code != want.Code || got.Type != want.Header().Get("Content-Type") || got.Body != want.Body.String() {
			t.Errorf("%s: reconstructed status, content type or body differs from proxy reply", target)
		}
	}
	replay(s.Engine.Key, idA, n, http.StatusOK, first)
	replay(s.Engine.Key, idB, n, http.StatusOK, second)
	replay(s.Engine.Key, idA, n+1, http.StatusOK, head)
	replay(s.Engine.Key, idB, n+1, http.StatusNotFound, nil)
	replay([]byte("other-deployment"), idA, n, http.StatusConflict, nil)
}
