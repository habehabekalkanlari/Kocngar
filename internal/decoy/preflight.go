package decoy

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/saenel/ArtexFight/internal/games"
	"html"
	"io"
	"net/url"
	"regexp"
	"strings"
)

var errIsolation = errors.New("decoy isolation self-test failed")

// Only inert markup and root-relative navigation belong in the operations page.
var inertTag = regexp.MustCompile(`<!doctype html>|<html lang="tr">|</html>|</?(?:title|h1|p|nav)>|</a>|<a href="/[a-zA-Z0-9_?=./-]+">|<meta name="access" content="koc_[a-z0-9_]+">`)
var activeURL = regexp.MustCompile(`(?i)//|\\\\|(?:https?|ftp|wss?|javascript|vbscript|data):`)

// CheckIsolation exercises Render locally. Configuration values are comparison
// targets only; never feed them into a View or include output in diagnostics.
func CheckIsolation(key []byte, forbidden ...string) error {
	const probe = "private-preflight-canary.test"
	needles := []string{probe}
	if len(key) >= 8 {
		needles = append(needles, string(key), hex.EncodeToString(key), base64.StdEncoding.EncodeToString(key))
	}
	for _, value := range forbidden {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		addr := value
		if !strings.Contains(addr, "://") {
			addr = "//" + addr
		}
		if u, err := url.Parse(addr); err == nil && u.Hostname() != "" {
			host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
			// Single-label service names can also be ordinary template words.
			// The synthetic address namespace deliberately uses example.invalid.
			if host == "example.invalid" || (!strings.ContainsAny(host, ".:") && len(host) < 16) {
				needles = append(needles, `"host":"`+host+`"`, `"stage":"`+host+`"`)
				continue
			}
			needles = append(needles, host)
		} else if len(value) >= 8 {
			needles = append(needles, value)
		}
	}
	var v View
	v.Step, v.Route, v.Epoch = 1, "api", 1
	for profile := range profileSchemas {
		v.Profile = profile
		if err := checkResponse(Render(key, v), needles); err != nil {
			return err
		}
	}
	v.Profile = ""
	for _, kind := range []string{"collection", "identity", "action", "item"} {
		v.Twin = kind
		if err := checkResponse(Render(key, v), needles); err != nil {
			return err
		}
	}
	v.Twin = ""
	for _, theme := range []string{"api", "admin", "cloud", "database"} {
		for level := 1; level <= 7; level++ {
			for _, outcome := range []string{"clue", "solved"} {
				v.Game = &games.Frame{Theme: theme, Level: level, Outcome: outcome, Action: "read", Extra: true, Hint: true}
				if err := checkResponse(Render(key, v), needles); err != nil {
					return err
				}
			}
		}
	}
	v.Game = nil
	v.ID, v.State, v.Signals = probe, probe, []string{probe}
	v.FirstRoutes, v.Theme = []string{probe}, probe
	for _, route := range []string{"repo", "admin", "approval", "backup", "config", "manifest", "history", "staging", "archive", "api", "docs", "other"} {
		v.Route = route
		v.Step, v.Page, v.Source, v.Fiction = 1, 0, "", ""
		v.Theme, v.Affinity = route, ""
		v.Post, v.Head, v.Verb = false, false, "GET"
		if err := checkResponse(Render(key, v), needles); err != nil {
			return err
		}
		v.Step, v.Page, v.Source = 9, lastPage, probe
		v.Theme, v.Affinity = probe, probe
		v.Fiction = `<script>preflight()</script>`
		for _, verb := range []string{"GET", "HEAD", "POST"} {
			v.Post, v.Head, v.Verb = verb == "POST", verb == "HEAD", verb
			if err := checkResponse(Render(key, v), needles); err != nil {
				return err
			}
		}
	}
	v.Step, v.Route, v.Post, v.Verb = 12, "admin", false, "GET"
	v.Fiction = "https://" + probe
	if err := checkResponse(Render(key, v), needles); err != nil {
		return err
	}
	v.Step, v.Fiction = 11, probe
	if err := checkResponse(Render(key, v), needles); err != nil {
		return err
	}
	v.Step = 6
	for _, kind := range []string{"auth", "reset", "checkout", "api", "other"} {
		v.Mutation = kind
		for _, verb := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			v.Verb, v.Post = verb, verb == "POST"
			for step := 1; step <= 3; step++ {
				v.WriteStep = step
				if err := checkResponse(Render(key, v), needles); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func checkResponse(r Response, needles []string) error {
	body := r.Body
	switch r.Type {
	case "text/html":
		if strings.Contains(inertTag.ReplaceAllString(body, ""), "<") {
			return errIsolation
		}
		body = html.UnescapeString(body)
	case "application/json":
		if !json.Valid([]byte(body)) {
			return errIsolation
		}
		// Inspect decoded values too, including escaped separators and Unicode.
		var decoded strings.Builder
		d := json.NewDecoder(strings.NewReader(body))
		for {
			token, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return errIsolation
			}
			if s, ok := token.(string); ok {
				decoded.WriteString(s)
				decoded.WriteByte('\n')
			}
		}
		body = decoded.String()
	case "text/plain":
		body = html.UnescapeString(body)
	default:
		return errIsolation
	}
	if strings.Contains(r.Body, "<") && r.Type != "text/html" ||
		activeURL.MatchString(body) {
		return errIsolation
	}
	output := strings.ToLower(r.Type + "\n" + r.Body + "\n" + body)
	for _, needle := range needles {
		if strings.Contains(output, strings.ToLower(needle)) {
			return errIsolation
		}
	}
	return nil
}
