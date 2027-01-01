// Package decoy renders only synthetic inputs. Never pass upstream responses here.
package decoy

import (
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/games"
)

type View struct {
	Game     *games.Frame `json:",omitempty"`
	Twin     string       `json:",omitempty"`
	Revision int          `json:",omitempty"`
	Busy     bool         `json:",omitempty"`
	Profile  string       `json:",omitempty"`
	Bait     string       `json:",omitempty"`
	Epoch    int64        `json:",omitempty"`
	engine.Decision
	Page       int
	Post, Head bool
	Fiction    string `json:",omitempty"`
	Mutation   string `json:",omitempty"`
	Verb       string `json:",omitempty"`
	WriteStep  int    `json:",omitempty"`
}
type Response struct {
	Code       int
	Type, Body string
}

var marker = regexp.MustCompile(`koc_([0-9a-f]{24}_[a-z]+_[0-9]{1,10})_([0-9a-f]{24})`)
var campaignID = regexp.MustCompile(`^[0-9a-f]{24}$`)
var accessTag = regexp.MustCompile(`koc_([0-9a-f]{24}_[a-z]*access_[0-9]{1,10})_[0-9a-f]{24}`)

// IssuedAccess is used only on generated output, never to verify inbound data.
func IssuedAccess(body string) string {
	if m := accessTag.FindStringSubmatch(body); m != nil {
		return strings.Clone(m[1])
	}
	return ""
}

func Source(key []byte, text string) string {
	return sourceAt(key, text, time.Now().Unix()/900, true)
}

// Live requests accept only the current or preceding 15-minute signing epoch.
func LiveSource(key []byte, text string) string {
	return sourceAt(key, text, time.Now().Unix()/900, false)
}
func profMarker(key []byte, v View) string {
	payload := fmt.Sprintf("%s_%s%srecord_%d", v.ID, v.Profile, markerPrefix(v.Route), v.Step/12)
	return "koc_" + payload + "_" + markerSignature(key, payload, v.Epoch)
}
func markerSignature(key []byte, payload string, epoch int64) string {
	if epoch == 0 {
		return engine.Hash(key, "tag:"+payload)
	}
	return engine.Hash(key, fmt.Sprintf("tag:%d:%s", epoch, payload))
}
func sourceAt(key []byte, text string, epoch int64, legacy bool) string {
	for _, m := range marker.FindAllStringSubmatchIndex(text, 32) {
		left, _ := utf8.DecodeLastRuneInString(text[:m[0]])
		right, _ := utf8.DecodeRuneInString(text[m[1]:])
		if tokenChar(left) || tokenChar(right) {
			continue
		}
		payload, signature := text[m[2]:m[3]], text[m[4]:m[5]]
		for _, slot := range []int64{epoch, epoch - 1, 0} {
			if slot == 0 && !legacy {
				continue
			}
			if hmac.Equal([]byte(markerSignature(key, payload, slot)), []byte(signature)) {
				return payload
			}
		}
	}
	return ""
}

func tokenChar(r rune) bool {
	return r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

var companyPrefixes = [...]string{"boğaziçi-", "anadolu-", "şehir-"}
var personFirstNames = [...]string{"Ayşe", "Mehmet", "Elif", "Burak", "Zeynep", "Can"}
var personLastNames = [...]string{"Yılmaz", "Çelik", "Şahin", "Öztürk", "Aydın", "Gökçe"}
var partnerNames = [...]string{"kuzey ortaklığı", "güneş ticaret", "şehir lojistik", "marmara taşımacılık"}

func personName(seed string, n int) string {
	first := personFirstNames[(int(seed[n%len(seed)])+n)%len(personFirstNames)]
	last := personLastNames[(int(seed[(n+5)%len(seed)])+3*n)%len(personLastNames)]
	return first + " " + last
}

func personEmail(seed string, n int, marker string) string {
	local := strings.ToLower(strings.ReplaceAll(personName(seed, n), " ", "."))
	return local + "." + marker + "@example.invalid"
}

// Empty themes are legacy recordings. Only fixed vocabulary enters signed tags.
func markerPrefix(theme string) string {
	switch theme {
	case "api", "admin", "repo", "archive", "approval", "manifest", "staging", "history", "docs":
		return theme
	default:
		return ""
	}
}

type object = map[string]any

func jsonResponse(code int, data object) Response {
	b, _ := json.Marshal(data)
	return Response{code, "application/json", string(b)}
}

const (
	pageSize = 24
	lastPage = 999
)

// Recheck recorded notes at the display boundary, including during replay.
func statusNote(text string) string {
	if len(text) > 256 || !utf8.ValidString(text) || strings.TrimSpace(text) == "" ||
		strings.Contains(text, "//") || marker.MatchString(text) {
		return ""
	}
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return ""
		}
	}
	return " — " + text
}

// GameSeed derives a stable clue independently of expiring canary signatures.
func GameSeed(key []byte, id string, level int) string {
	return engine.Hash(key, fmt.Sprintf("vault:v1:%s:%d", id, level))
}

// Derive the deployment clock from recorded steps so replay needs no wall clock.
func Render(key []byte, v View) Response {
	if !campaignID.MatchString(v.ID) {
		v.ID = engine.Hash(key, "campaign:"+v.ID)
	}
	if v.Mutation != "" {
		return shadow(key, v)
	}
	if f := v.Game; f != nil && !v.Busy {
		payload := fmt.Sprintf("%s_vault_%d", v.ID, f.Level)
		tag := "koc_" + payload + "_" + markerSignature(key, payload, v.Epoch)
		return Response{200, "application/json", games.Render(*f, GameSeed(key, v.ID, f.Level), tag)}
	}
	if v.Busy || v.Step%11 == 0 {
		return Response{429, "application/json", `{"status":"maintenance","queue":"retry","retry_after":15}`}
	}
	v.Page = min(lastPage, max(0, v.Page))
	if v.Bait != "" {
		if res, ok := baitResponse(key, v); ok {
			return res
		}
	}
	if v.Twin != "" {
		if res, ok := twinResponse(key, v); ok {
			return res
		}
	}
	if v.Profile != "" {
		if res, ok := profileResponse(key, v); ok {
			return res
		}
	}
	route := v.Route
	if route == "other" || route == "docs" {
		route = v.Affinity
		if route == "" {
			route = v.Theme
		}
	}
	tag := func(kind string, n int) string {
		s := fmt.Sprintf("%s_%s_%d", v.ID, kind, n)
		return "koc_" + s + "_" + markerSignature(key, s, v.Epoch)
	}
	seed := engine.Hash(key, "world:"+v.ID)
	profile := seed[6] % 3
	name := companyPrefixes[profile] + seed[:6]
	release, candidate := "3.8.0", "3.8.1"
	previous := engine.Hash(key, seed)
	generation := v.Step / 12
	progress := v.Step % 12
	prefix := markerPrefix(v.Theme)
	token := tag(prefix+"access", generation)
	query := fmt.Sprintf("?page=%d", v.Page)
	// Reserve one page range per generation so old links remain attributable.
	archive := "/archive/" + tag(prefix+"document", generation*(lastPage+1)+v.Page) + query
	orders := "/api/orders" + query
	queue := max(1, 6-progress/2)
	status := "dağıtılıyor"
	if progress >= 8 {
		status = "onay bekliyor"
	}
	if v.Source != "" && v.Source != fmt.Sprintf("%s_%saccess_%d", v.ID, prefix, generation) {
		status = "inceleme gerekli"
	}
	note := statusNote(v.Fiction)
	status += note
	deployment := object{"status": status, "percent": min(95, 55+progress*5), "queue": queue, "approval": "/approval"}
	stage := object{"host": name + ".invalid", "manifest": "/manifest.json", "revision": seed, "version": candidate}
	switch profile {
	case 0:
		stage["workers"] = []string{name + "-01", name + "-02"}
	case 1:
		stage["cluster"] = object{"name": name, "replicas": 3}
	case 2:
		stage["slots"] = object{"blue": previous, "green": seed}
	}
	data := object{
		"service": name, "release": release, "revision": previous, "staging": stage,
		"snapshot": archive, "api": orders, "config": "/config.json", "admin": "/admin", "access": token,
	}
	if v.Step >= 4 {
		data["deployment"] = deployment
	}
	if v.Step >= 8 {
		data["history"] = "/history"
		data["repository"] = "/.git/HEAD"
	}
	if v.Step%11 >= 9 {
		data["maintenance"] = object{"status": "planlandı", "duration_seconds": 15}
	}
	switch route {
	case "repo":
		return Response{200, "text/plain", fmt.Sprintf("ref: refs/heads/main\n%s staging %s %s%s\n%s release %s %s\nconfig: /config.json\nmanifest: /manifest.json\nhistory: /history\narchive: %s\naccess: %s\n", seed, name, candidate, html.EscapeString(note), previous, name, release, archive, token)}
	case "admin":
		if !v.Post {
			return Response{200, "text/html", fmt.Sprintf(`<!doctype html><html lang="tr"><title>%s Operasyonlar</title><h1>Operasyonlar</h1><p>Hazırlık %s: %s</p><nav><a href="/approval">Onay kuyruğu (%d)</a> <a href="/history">Dağıtım geçmişi</a> <a href="/staging">Hazırlık</a> <a href="%s">Anlık görüntü</a></nav><meta name="access" content="%s"></html>`, name, candidate, html.EscapeString(status), queue, archive, token)}
		}
		fallthrough
	case "approval":
		if v.Post {
			return jsonResponse(403, object{"error": "onay bekliyor", "queue": queue, "status": "/approval"})
		}
		data["queue"], data["status"], data["history"] = queue, "onay bekliyor"+note, "/history"
	case "backup", "config":
		data["stage"], data["environment"] = name+".invalid", "/staging"
	case "manifest":
		data["files"] = []string{"/config.json", archive, orders}
		data["repository"], data["environment"] = "/.git/HEAD", "/staging"
	case "history":
		data["changes"] = []object{
			{"version": candidate, "revision": seed, "environment": "/staging", "status": status},
			{"version": release, "revision": previous, "environment": "üretim", "status": "etkin"},
		}
	case "staging":
		data["deployment"], data["token"], data["history"] = deployment, token, "/history"
	case "archive":
		data["backup"] = object{"page": v.Page, "orders": orders, "count": pageSize, "manifest": "/manifest.json"}
	default:
		type record struct{ Tenant, Email, Order, Status, Partner string }
		tenants := make(map[string]string)
		rows := make([]record, pageSize)
		for i := range rows {
			n := v.Page*pageSize + i
			tenant := fmt.Sprintf("%s-%d", name, n%4)
			partner := partnerNames[n%len(partnerNames)] + "-" + seed[:5]
			tenants[tenant] = partner
			rows[i] = record{tenant, personEmail(seed, n, tag("user", n)), fmt.Sprintf("%s-%d", seed[:5], n), "bekliyor", partner}
		}
		data["page"], data["records"], data["token"] = v.Page, rows, token
		data["deployment"], data["partners"] = deployment, "/api/partners"
		data["tenant_partners"] = tenants
		data["page_size"], data["total"], data["total_pages"] = pageSize, pageSize*(lastPage+1), lastPage+1
		if v.Page > 0 {
			data["prev"] = fmt.Sprintf("/api/orders?page=%d", v.Page-1)
		}
		if v.Page < lastPage {
			data["next"] = fmt.Sprintf("/api/orders?page=%d", v.Page+1)
		}
	}
	return jsonResponse(200, data)
}
