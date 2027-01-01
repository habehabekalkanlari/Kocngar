package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestHTTPPolicyOwnerBypass(t *testing.T) {
	s, _ := setup(t)
	s.Owner = "test-owner"
	login := httptest.NewRequest("POST", "/.well-known/koc-owner", strings.NewReader("key=test-owner"))
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, login)
	if w.Code != http.StatusSeeOther || len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].Name != "koc_owner" {
		t.Fatal("owner login failed")
	}
	r := httptest.NewRequest("GET", "/account", nil)
	r.AddCookie(w.Result().Cookies()[0])
	r.AddCookie(&http.Cookie{Name: "app", Value: "session"})
	names := []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Prefix",
		"X-Real-IP", "X-AF-Peer", "True-Client-IP", "CF-Connecting-IP", "X-Client-IP",
		"X-HTTP-Method-Override", "X-Method-Override", "X-Original-URL", "X-Rewrite-URL", "X_Forwarded_Host"}
	for _, name := range names {
		r.Header.Set(name, "example")
	}
	var event report.Event
	s.Add = func(e report.Event) { event = e }
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, name := range names {
			if r.Header.Get(name) != "" {
				t.Errorf("retained %s", name)
			}
		}
		if r.Header.Get("Cookie") != "app=session" {
			t.Error("incorrect application cookies")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent || event.Route != "allowlisted" {
		t.Fatalf("owner bypass: status %d, route %q", w.Code, event.Route)
	}
}

func TestOwnerLoginPageTurkish(t *testing.T) {
	s, _ := setup(t)
	s.Owner = "test-owner"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/.well-known/koc-owner", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{`<html lang="tr">`, "Sahip erişimi", "Sahip anahtarı", "Bu bendim"} {
		if !strings.Contains(body, want) {
			t.Fatalf("owner login missing %q: %s", want, body)
		}
	}
	for _, old := range []string{"Owner access", "Owner key", "This was me"} {
		if strings.Contains(body, old) {
			t.Fatalf("untranslated %q still on owner login", old)
		}
	}
}

func TestLegacyOwnerPathNotFound(t *testing.T) {
	s, _ := setup(t)
	s.Owner = "test-owner"
	legacy := "/.well-known/a" + "f-owner"
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, legacy, strings.NewReader("key=test-owner"))
		if method == "POST" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		s.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound || len(w.Result().Cookies()) != 0 {
			t.Fatalf("legacy owner path %s: status %d cookies %v", method, w.Code, w.Result().Cookies())
		}
	}
}

func TestHTTPPolicyMetadata(t *testing.T) {
	s, _ := setup(t)
	s.Trusted = []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}
	s.Origin = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unexpected origin request") })
	for _, tc := range []struct {
		name      string
		ip, proto []string
	}{
		{"missing", nil, nil},
		{"duplicate", []string{"192.0.2.2", "192.0.2.2"}, nil},
		{"list", []string{"192.0.2.2, 192.0.2.3"}, nil},
		{"zone", []string{"fe80::1%local"}, nil},
		{"unspecified", []string{"::"}, nil},
		{"duplicate scheme", []string{"192.0.2.2"}, []string{"http", "https"}},
		{"unknown scheme", []string{"192.0.2.2"}, []string{"other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = "192.0.2.1:1234"
			for _, v := range tc.ip {
				r.Header.Add("X-Real-IP", v)
			}
			for _, v := range tc.proto {
				r.Header.Add("X-Forwarded-Proto", v)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d", w.Code)
			}
		})
	}
}

func TestHTTPPolicyMiddleware(t *testing.T) {
	s, _ := setup(t)
	for _, tc := range []struct {
		peer          string
		count, status int
	}{
		{"127.0.0.1:1234", 1, 204},
		{"[::1]:1234", 2, 400},
		{"192.0.2.1:1234", 1, 400},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer
		for range tc.count {
			r.Header.Add("X-AF-Peer", "2001:db8::1")
		}
		w := httptest.NewRecorder()
		s.Middleware(w, r)
		if w.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.peer, w.Code, tc.status)
		}
	}
}

func TestHTTPPolicyBody(t *testing.T) {
	s, _ := setup(t)
	s.Origin = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unexpected origin request") })
	for _, framing := range []string{"short body", "inconsistent length", "inconsistent encoding"} {
		t.Run(framing, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/form", strings.NewReader("sample"))
			switch framing {
			case "short body":
				r.ContentLength++
			case "inconsistent length":
				r.Header.Set("Content-Length", "7")
			case "inconsistent encoding":
				r.TransferEncoding = []string{"chunked"}
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d", w.Code)
			}
		})
	}
}

func TestHTTPPolicyDelayCancellation(t *testing.T) {
	s, _ := setup(t)
	s.Max = time.Second
	var event report.Event
	s.Add = func(e report.Event) { event = e }
	s.Engine.Limits.Challenge = 0
	s.Engine.Limits.Decoy = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequestWithContext(ctx, "GET", "/sample", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if event.Status != 499 || w.Body.Len() != 0 || len(s.Slots) != 0 {
		t.Fatalf("cancelled response: status %d, bytes %d, slots %d", event.Status, w.Body.Len(), len(s.Slots))
	}
}
