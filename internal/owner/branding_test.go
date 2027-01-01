package owner

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrandedOwnerPages(t *testing.T) {
	dir := t.TempDir()
	a, err := New(":9090", dir, "", "")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.Protect(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	if w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), `realm="Koçngar"`) {
		t.Fatalf("unexpected auth challenge: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}

	key := strings.Repeat("x", 40)
	b, err := New("127.0.0.1:9090", t.TempDir(), key, "https://site.invalid")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "http://localhost:9090/manage", nil)
	r.Header.Set("Origin", "http://localhost:9090")
	r.SetBasicAuth("owner", key)
	w = httptest.NewRecorder()
	b.Protect(http.NotFoundHandler()).ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "<title>Koçngar · Exceptions</title>") {
		t.Fatalf("unexpected manage page title: %s", w.Body.String())
	}
}
