package owner

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestBridgeRequiresLogin(t *testing.T) {
	dir := t.TempDir()
	first, err := New(":9090", dir, "", "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(":9090", dir, "", "")
	if err != nil || len(first.password) != 64 || a.password != first.password {
		t.Fatal("missing persisted dashboard key", err)
	}
	w := httptest.NewRecorder()
	a.Protect(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	if w.Code != 401 {
		t.Fatal("unauthenticated access", w.Code)
	}
}
func TestManagement(t *testing.T) {
	key := strings.Repeat("x", 40)
	a, err := New("127.0.0.1:9090", t.TempDir(), key, "https://site.invalid")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, origin, form string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:9090/manage", strings.NewReader(form))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.SetBasicAuth("owner", key)
		w := httptest.NewRecorder()
		a.Protect(http.NotFoundHandler()).ServeHTTP(w, r)
		return w
	}
	ip := netip.MustParseAddr("192.0.2.1")
	const form = "ip=192.0.2.1&action="
	if call("POST", "https://other.invalid", form+"allow").Code != 403 || a.Allowed(ip) {
		t.Fatal("accepted wrong origin")
	}
	if call("POST", "http://localhost:9090", form+"allow").Code != 303 || !a.Allowed(ip) {
		t.Fatal("allow failed")
	}
	if call("POST", "http://localhost:9090", form+"remove").Code != 303 || a.Allowed(ip) {
		t.Fatal("revoke failed")
	}
	w := call("GET", "", "")
	_, suffix, _ := strings.Cut(w.Body.String(), `name="ticket" value="`)
	ticket, _, _ := strings.Cut(suffix, `"`)
	if len(ticket) != 64 || a.Redeem(ticket, "wrong.invalid") || !a.Redeem(ticket, "site.invalid") || a.Redeem(ticket, "site.invalid") {
		t.Fatal("ticket not bound or single-use")
	}
}
