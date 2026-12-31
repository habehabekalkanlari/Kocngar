// Package decoy renders only synthetic inputs. Never pass upstream responses here.
package decoy

import (
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"github.com/saenel/ArtexFight/internal/engine"
	"regexp"
)

type View struct {
	engine.Decision
	Page       int
	Post, Head bool
}
type Response struct {
	Code       int
	Type, Body string
}

var marker = regexp.MustCompile(`af_([0-9a-f]{24}_[a-z]+_[0-9]{1,10})_([0-9a-f]{24})`)

func Source(key []byte, text string) string {
	for _, m := range marker.FindAllStringSubmatch(text, 32) {
		if hmac.Equal([]byte(engine.Hash(key, "tag:"+m[1])), []byte(m[2])) {
			return m[1]
		}
	}
	return ""
}
func Render(key []byte, v View) Response {
	tag := func(kind string, n int) string {
		s := fmt.Sprintf("%s_%s_%d", v.ID, kind, n)
		return "af_" + s + "_" + engine.Hash(key, "tag:"+s)
	}
	seed := engine.Hash(key, "world:"+v.ID)
	name := "atlas-" + seed[:6]
	generation := v.Step / 12
	token := tag("access", generation)
	archive := "/archive/" + tag("document", v.Page) + "?page=" + fmt.Sprint(v.Page)
	next := fmt.Sprintf("/api/orders?page=%d", v.Page+1)
	route := v.Route
	if route == "other" || route == "docs" {
		route = v.Theme
	}
	if v.Step%11 == 0 {
		return Response{429, "application/json", `{"status":"maintenance","queue":"retry"}`}
	}
	switch route {
	case "repo":
		return Response{200, "text/plain", fmt.Sprintf("ref: refs/heads/main\n%s release %s 3.8.1\n%s rotate staging access\nmanifest: /config.json\narchive: %s\n", seed, name, engine.Hash(key, seed), archive)}
	case "admin":
		if v.Post {
			return Response{403, "application/json", fmt.Sprintf(`{"error":"approval pending","queue":%d,"status":"%s"}`, 6-v.Step%6, archive)}
		}
		return Response{200, "text/html", fmt.Sprintf(`<!doctype html><title>%s Operations</title><h1>Operations</h1><form method="post" action="/admin"><label>Approval reference <input name="reference" autocomplete="off"></label><button>Sign in</button></form><a href="%s">Deployment history</a>`, name, archive)}
	case "backup":
		return Response{200, "application/json", fmt.Sprintf(`{"service":"%s","stage":"%s.invalid","release":"3.8.0","access":"%s","admin":"/admin","snapshot":"%s","api":"%s"}`, name, name, token, archive, next)}
	}
	type record struct{ Tenant, Email, Order, Status string }
	rows := []record{}
	for i := 0; i < 24; i++ {
		n := v.Page*24 + i
		rows = append(rows, record{fmt.Sprintf("%s-%d", name, n%4), tag("user", n) + "@example.invalid", fmt.Sprintf("%s-%d", seed[:5], n), "pending"})
	}
	status := "deploying"
	if v.Source != "" && v.Source != fmt.Sprintf("%s_access_%d", v.ID, generation) {
		status = "review required"
	}
	b, _ := json.Marshal(map[string]any{
		"service": name, "records": rows, "token": token, "next": next, "snapshot": archive,
		"config": "/config.json", "partners": "/api/partners", "admin": "/admin",
		"staging":    map[string]any{"host": name + ".invalid", "manifest": "/backup/manifest.json", "revision": seed},
		"deployment": map[string]any{"status": status, "percent": 70 + v.Step%6*5},
	})
	return Response{200, "application/json", string(b)}
}
