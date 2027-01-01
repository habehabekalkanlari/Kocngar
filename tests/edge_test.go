package tests

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"testing"

	"github.com/saenel/ArtexFight/internal/proxy"
)

func TestEdgeForwarding(t *testing.T) {
	for _, tc := range []struct {
		name, peer, wantIP, wantProto string
	}{
		{"trusted", "192.0.2.1:1234", "203.0.113.5", "https"},
		{"untrusted", "192.0.2.2:1234", "192.0.2.2", "http"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := setup(t)
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for key, want := range map[string][]string{
					"X-Forwarded-For":   {tc.wantIP},
					"X-Forwarded-Proto": {tc.wantProto},
					"X-Real-IP":         nil,
					"Forwarded":         nil,
				} {
					if got := r.Header.Values(key); !slices.Equal(got, want) {
						t.Errorf("%s = %q, want %q", key, got, want)
					}
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer origin.Close()
			target, err := url.Parse(origin.URL)
			if err != nil {
				t.Fatal(err)
			}
			s.Origin = proxy.New(target, s.Engine).Origin
			s.Trusted = []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("User-Agent", "Browser")
			r.Header.Set("X-Real-IP", "203.0.113.5")
			r.Header.Set("X-Forwarded-For", "198.51.100.9")
			r.Header.Set("Forwarded", "for=198.51.100.9;proto=https")
			r.Header.Set("X-Forwarded-Proto", "https")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != http.StatusNoContent {
				t.Fatalf("expected origin response, got %d", w.Code)
			}
		})
	}
}

func TestEdgeTrustedHTTPSCookie(t *testing.T) {
	s, _ := setup(t)
	s.Trusted = []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}
	r := httptest.NewRequest(http.MethodGet, "/.env", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Set("X-Real-IP", "203.0.113.5")
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == "koc_session" {
			if !c.Secure {
				t.Error("koc_session missing Secure flag")
			}
			return
		}
	}
	t.Fatal("missing koc_session cookie")
}
