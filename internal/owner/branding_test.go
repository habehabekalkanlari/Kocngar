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
	body := w.Body.String()
	for _, want := range []string{
		`<html lang="tr">`,
		"<title>Koçngar · İstisnalar</title>",
		"Pano",
		"Geçici istisnalar",
		"Bu bendim · 15 dakika atla",
		"Bir dakika içinde kullanın. Bu yalnızca bu tarayıcı için geçerlidir.",
		"İstemci IP",
		"15 dk izin ver",
		"Geçici adres yok.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("manage page missing %q: %s", want, body)
		}
	}
	for _, old := range []string{"Temporary exceptions", "Dashboard", "Client IP", "Allow for 15 min", "Revoke", "No temporary addresses."} {
		if strings.Contains(body, old) {
			t.Fatalf("untranslated %q still on manage page", old)
		}
	}

	post := httptest.NewRequest("POST", "http://localhost:9090/manage", strings.NewReader("ip=192.0.2.1&action=allow"))
	post.Header.Set("Origin", "http://localhost:9090")
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	post.SetBasicAuth("owner", key)
	postW := httptest.NewRecorder()
	b.Protect(http.NotFoundHandler()).ServeHTTP(postW, post)
	if postW.Code != http.StatusSeeOther {
		t.Fatalf("allow failed: %d", postW.Code)
	}
	r = httptest.NewRequest("GET", "http://localhost:9090/manage", nil)
	r.SetBasicAuth("owner", key)
	w = httptest.NewRecorder()
	b.Protect(http.NotFoundHandler()).ServeHTTP(w, r)
	for _, want := range []string{"192.0.2.1", "tarihine kadar", "İptal et"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("manage page missing %q: %s", want, w.Body.String())
		}
	}
}

func TestOwnerErrorsTurkish(t *testing.T) {
	a, err := New("127.0.0.1:9090", t.TempDir(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.Protect(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/manage", nil))
	if w.Code != 403 || !strings.Contains(w.Body.String(), "AF_DASHBOARD_KEY ayarlayın") {
		t.Fatalf("unexpected manage error: %d %q", w.Code, w.Body.String())
	}
}
