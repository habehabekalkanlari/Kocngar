package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"
)

func TestValidateOrigin(t *testing.T) {
	if ValidateOrigin(nil) == nil {
		t.Fatal("accepted nil URL")
	}
	for raw, want := range map[string]bool{
		"https://example.org/api":     true,
		"http://app_service:8080":     true,
		"http://host.docker.internal": true,
		"http://172.18.0.2":           true,
		"http://[fd12::1]:8080":       true,
		"http://[::1]":                true,
		"http://127.0.0.1":            true,
		"http://user:pass@host":       false,
		"http://@host":                false,
		"http://host?":                false,
		"http://host?q=x":             false,
		"http://host/#fragment":       false,
		"http://:80":                  false,
		"http://host:65536":           false,
		"file:///tmp":                 false,
		"http://[::]":                 false,
		"http://169.254.169.254":      false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateOrigin(u); (err == nil) != want {
			t.Errorf("%s: want accepted=%t, got %v", raw, want, err)
		}
	}
}

func TestAddressPolicy(t *testing.T) {
	for _, addr := range []string{"::1", "127.0.0.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if !allowed(netip.MustParseAddr(addr), true) {
			t.Errorf("blocked webhook %s", addr)
		}
	}
	for _, addr := range []string{"10.0.0.1", "::ffff:192.168.0.1", "fd12::a", "100.64.0.1", "192.0.2.1", "2001:db8::1"} {
		ip := netip.MustParseAddr(addr)
		if !allowed(ip, false) || allowed(ip, true) {
			t.Errorf("expected origin-only access to %s", addr)
		}
	}
}

func TestDialDenied(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, webhook := range []bool{false, true} {
		tr := Transport(webhook)
		targets := []string{"0.0.0.0", "::", "224.0.0.1", "ff02::1", "fe80::1",
			"169.254.169.254", "::ffff:169.254.169.254", "100.100.100.200",
			"168.63.129.16", "fd00:ec2::254", "fd20:ce::254", "64:ff9b::a9fe:a9fe"}
		if webhook {
			targets = append(targets, "172.17.0.2", "fd00::1")
		}
		for _, host := range targets {
			conn, err := tr.DialContext(ctx, "tcp", net.JoinHostPort(host, "80"))
			if conn != nil {
				conn.Close()
			}
			if !errors.Is(err, errDestination) {
				t.Errorf("webhook=%t host=%s: expected policy denial, got %v", webhook, host, err)
			}
		}
	}
}

func TestBenignOrigin(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	u.Host = net.JoinHostPort("localhost", u.Port())
	if err := ValidateOrigin(u); err != nil {
		t.Fatal(err)
	}
	for _, webhook := range []bool{false, true} {
		tr := Transport(webhook)
		defer tr.CloseIdleConnections()
		if tr.Proxy != nil {
			t.Fatal("expected direct connections")
		}
		client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
		resp, err := client.Get(u.String())
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("unexpected response: %s", resp.Status)
		}
	}
}
