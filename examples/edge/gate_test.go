package edgeexample

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/edge"
)

func TestLocalChallenge(t *testing.T) {
	const ja4 = "t13d1516h2_0123456789ab_abcdef012345"
	token := hex.EncodeToString([]byte(rand.Text()))
	password := rand.Text()
	g := New(token, password)
	hook := httptest.NewTLSServer(http.HandlerFunc(g.Receive))
	defer hook.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credential forwarded")
		}
		w.WriteHeader(200)
	}))
	defer origin.Close()
	u, _ := url.Parse(origin.URL)
	proxy := httputil.NewSingleHostReverseProxy(u)
	proxy.Transport = origin.Client().Transport
	site := httptest.NewTLSServer(g.Wrap(proxy, func(*http.Request) (uint32, string) { return 64512, ja4 }))
	defer site.Close()
	check := func(client *http.Client, r *http.Request, want int) {
		t.Helper()
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want || (want == 401 && r.Method == "GET" && res.Header.Get("WWW-Authenticate") == "") {
			t.Fatalf("%s: got %s, want %d", r.URL.Path, res.Status, want)
		}
	}
	visit := func(path string, solve bool, want int) {
		r, _ := http.NewRequest("GET", site.URL+path, nil)
		if solve {
			r.SetBasicAuth("demo", password)
		}
		check(site.Client(), r, want)
	}
	send := func(v edge.Event, bearer string, want int) {
		body, _ := json.Marshal(v)
		r, _ := http.NewRequest("POST", hook.URL+"/feedback", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		r.Header.Set("Content-Type", "application/json")
		check(hook.Client(), r, want)
	}
	v := edge.Event{Campaign: "00112233445566778899aabb", Category: "admin", ASN: 64512, JA4: ja4, Expires: time.Now().Unix() + 600}
	send(v, token, 400)
	v.Expires = time.Now().Unix() + 60
	send(v, "invalid", 401)
	v.ASN++
	send(v, token, 204)
	visit("/login", false, 200)
	v.ASN--
	send(v, token, 204)
	visit("/api", false, 200)
	visit("/login", false, 401)
	visit("/login", true, 200)
	g.mu.Lock()
	g.until[key{"admin", 64512, ja4}] = time.Now().Unix()
	g.mu.Unlock()
	visit("/login", false, 200)
}
