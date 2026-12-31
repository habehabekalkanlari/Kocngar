package edge

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
)

func TestSender(t *testing.T) {
	token := strings.Repeat("x", 32)
	t.Setenv("ARTEXFIGHT_EDGE_TOKEN", token)
	got := make(chan Event, 3)
	release := make(chan struct{})
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/hook" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("unexpected destination or credentials")
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var v Event
		if json.Unmarshal(b, &v) != nil || strings.Contains(string(b), "private") || !v.Valid(time.Now()) {
			t.Error("invalid feedback")
		}
		got <- v
		<-release
		http.Redirect(w, r, "/elsewhere", 307)
	}))
	defer s.Close()
	e, err := newSender(Config{Enabled: true, Webhook: s.URL + "/hook", QueueSize: 1}, s.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	defer close(release)
	r := httptest.NewRequest("GET", "/private?private", nil)
	r.Header.Set("Cookie", "private")
	r.Header.Set("AF-Edge-ASN", "64512")
	r.Header.Set("AF-Edge-JA4", "t13d1516h2_0123456789ab_abcdef012345")
	d := engine.Decision{ID: "00112233445566778899aabb", Route: "admin", Source: "private"}
	next := func() Event {
		select {
		case v := <-got:
			return v
		case <-time.After(4 * time.Second):
			t.Fatal("no event")
			return Event{}
		}
	}
	e.Observe(r, d, false)
	if v := next(); v.ASN != 0 || v.JA4 != "" {
		t.Fatal("untrusted metadata")
	}
	e.Observe(r, d, true)
	e.Observe(r, d, true)
	if e.dropped.Load() != 1 {
		t.Fatal("queue limit")
	}
	release <- struct{}{}
	if v := next(); v.ASN != 64512 || v.JA4 != r.Header.Get("AF-Edge-JA4") || v.Campaign != d.ID || v.Category != d.Route {
		t.Fatal("metadata mismatch")
	}
	r.Header.Add("AF-Edge-ASN", "64513")
	r.Header.Set("AF-Edge-JA4", "private")
	e.Observe(r, d, true)
	release <- struct{}{}
	if v := next(); v.ASN != 0 || v.JA4 != "" {
		t.Fatal("invalid metadata")
	}
	if e.failed.Load() != 2 {
		t.Fatal("redirect handling")
	}
}

func TestConfiguration(t *testing.T) {
	t.Setenv("ARTEXFIGHT_EDGE_TOKEN", strings.Repeat("x", 32))
	for _, c := range []Config{
		{Webhook: "http://localhost"},
		{Webhook: "https://localhost/?token=x"},
		{Webhook: "https://user@localhost"},
		{Webhook: "https://localhost", TTLSeconds: 301},
		{Webhook: "https://localhost", QueueSize: 4097},
	} {
		c.Enabled = true
		if e, err := New(c); err == nil {
			e.Close()
			t.Fatal("accepted invalid config")
		}
	}
}
