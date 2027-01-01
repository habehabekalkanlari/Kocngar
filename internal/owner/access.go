// Package owner adds authenticated, temporary overrides to the read-only dashboard.
package owner

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Access struct {
	mu             sync.Mutex
	password, site string
	exceptions     map[netip.Addr]time.Time
	tickets        map[string]time.Time
}

func random() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Local dashboards remain read-only without an explicitly configured password.
// Docker bridge traffic is not loopback, even when published only to localhost.
func New(addr, dir, password, site string) (*Access, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if site != "" {
		u, err := url.Parse(site)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
			return nil, errors.New("AF_PUBLIC_URL bir HTTPS adresi olmalı")
		}
		site = "https://" + u.Host
	}
	if password == "" && !net.ParseIP(host).IsLoopback() {
		path := filepath.Join(dir, "dashboard.key")
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			b = []byte(random() + "\n")
			err = os.WriteFile(path, b, 0600)
		}
		if err != nil {
			return nil, err
		}
		password = strings.TrimSpace(string(b))
		if password == "" {
			return nil, errors.New("boş pano anahtarı")
		}
	}
	if password != "" && len(password) < 32 {
		return nil, errors.New("AF_DASHBOARD_KEY en az 32 rastgele karakter içermelidir")
	}
	return &Access{password: password, site: site, exceptions: map[netip.Addr]time.Time{}, tickets: map[string]time.Time{}}, nil
}
func (a *Access) Enabled() bool { return a.password != "" }
func (a *Access) Allowed(ip netip.Addr) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.exceptions[ip])
}
func (a *Access) Redeem(ticket, host string) bool {
	if a.site == "" || !strings.EqualFold("https://"+host, a.site) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	expiry := a.tickets[ticket]
	delete(a.tickets, ticket)
	return time.Now().Before(expiry)
}
func (a *Access) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "localhost tüneli kullanın", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if a.Enabled() {
			user, pass, ok := r.BasicAuth()
			if !ok || user != "owner" || !hmac.Equal([]byte(pass), []byte(a.password)) {
				w.Header().Set("WWW-Authenticate", `Basic realm="Koçngar"`)
				http.Error(w, "pano kimlik doğrulaması gerekli", 401)
				return
			}
		}
		if r.URL.Path != "/manage" {
			next.ServeHTTP(w, r)
			return
		}
		if !a.Enabled() {
			http.Error(w, "Geçici istisnaları etkinleştirmek için AF_DASHBOARD_KEY ayarlayın.", 403)
			return
		}
		a.manage(w, r)
	})
}
func (a *Access) manage(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	a.mu.Lock()
	for ip, t := range a.exceptions {
		if !now.Before(t) {
			delete(a.exceptions, ip)
		}
	}
	for token, t := range a.tickets {
		if !now.Before(t) {
			delete(a.tickets, token)
		}
	}
	a.mu.Unlock()
	if r.Method == "POST" {
		if r.Header.Get("Origin") != "http://"+r.Host && r.Header.Get("Origin") != "https://"+r.Host {
			http.Error(w, "geçersiz kaynak", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		ip, err := netip.ParseAddr(strings.TrimSpace(r.PostFormValue("ip")))
		if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			http.Error(w, "tek bir IP adresi girin", 400)
			return
		}
		ip = ip.Unmap()
		a.mu.Lock()
		defer a.mu.Unlock()
		switch r.PostFormValue("action") {
		case "remove":
			delete(a.exceptions, ip)
		case "allow":
			if len(a.exceptions) >= 128 {
				http.Error(w, "istisna sınırına ulaşıldı", 409)
				return
			}
			a.exceptions[ip] = now.Add(15 * time.Minute)
		default:
			http.Error(w, "bilinmeyen işlem", 400)
			return
		}
		http.Redirect(w, r, "/manage", 303)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "yönteme izin verilmiyor", 405)
		return
	}
	a.mu.Lock()
	rows := map[string]string{}
	for ip, t := range a.exceptions {
		rows[ip.String()] = t.UTC().Format(time.RFC3339)
	}
	token := ""
	if a.site != "" && len(a.tickets) < 64 {
		token = random()
		a.tickets[token] = now.Add(time.Minute)
	}
	a.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self' "+a.site)
	page.Execute(w, struct {
		Rows         map[string]string
		Site, Ticket string
	}{rows, a.site, token})
}

var page = template.Must(template.New("manage").Parse(`<!doctype html><html lang="tr"><meta charset="utf-8"><title>Koçngar · İstisnalar</title>
<style>body{background:#10151d;color:#eee;font:17px system-ui;margin:6vw;max-width:720px}input,button{padding:.6em;margin:.3em}a{color:#7eead3}</style>
<a href="/">Pano</a><h1>Geçici istisnalar</h1>
{{if .Ticket}}<form method="post" action="{{.Site}}/.well-known/koc-owner"><input type="hidden" name="ticket" value="{{.Ticket}}"><button>Bu bendim · 15 dakika atla</button> {{.Site}}</form><p>Bir dakika içinde kullanın. Bu yalnızca bu tarayıcı için geçerlidir.</p>{{end}}
<p>Bir IP adresine 15 dakika izin verin. Bu adresi paylaşan herkes puanlamayı atlar. Tarayıcı atlamasını tercih edin. Yeniden başlatma geçici adresleri temizler. Kalıcı CIDR'ler yapılandırmanızda kalır.</p>
<form method="post"><label>İstemci IP <input required name="ip"></label><button name="action" value="allow">15 dk izin ver</button></form>
{{range $ip,$until:=.Rows}}<form method="post">{{$ip}} · {{$until}} tarihine kadar <input type="hidden" name="ip" value="{{$ip}}"><button name="action" value="remove">İptal et</button></form>{{else}}<p>Geçici adres yok.</p>{{end}}</html>`))
