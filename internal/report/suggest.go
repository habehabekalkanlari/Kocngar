package report

import (
	"fmt"
	pathpkg "path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
)

// SignatureDraft is a human-reviewable YAML suggestion. Nothing writes it to disk.
type SignatureDraft struct {
	Campaign    string
	Path        string
	Count       int
	Phase       string
	Description string
	YAML        string
}

var (
	markerToken = regexp.MustCompile(`koc_[a-z0-9_]+`)
	uuidToken   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	longHex     = regexp.MustCompile(`^[0-9a-f]{8,}$`)
	hexInside   = regexp.MustCompile(`[0-9a-f]{12,}`)
	digits      = regexp.MustCompile(`[0-9]+`)
	idToken     = regexp.MustCompile(`^[a-z0-9_-]{12,}$`)
)

func cleanPath(raw string) string {
	p := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = pathpkg.Clean(p)
	if p == "." {
		return "/"
	}
	return p
}

func isNoisePath(p string) bool {
	switch p {
	case "/", "/favicon.ico", "/robots.txt", "/.well-known/koc-owner",
		"/weekly", "/timeline", "/report", "/replay", "/related", "/settings",
		"/llm", "/llm/disable", "/manage":
		return true
	}
	return strings.HasPrefix(p, "/favicon.") ||
		strings.HasPrefix(p, "/.well-known/koc-owner/") ||
		p == "/dashboard" || strings.HasPrefix(p, "/dashboard/")
}

func matchesSignaturePath(p string, paths []string) bool {
	for _, prefix := range paths {
		if prefix != "" && engine.PathMatches(p, prefix) {
			return true
		}
	}
	return false
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func mixedID(s string) bool {
	if !idToken.MatchString(s) {
		return false
	}
	letter, digit := false, false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			letter = true
		case r >= '0' && r <= '9':
			digit = true
		}
	}
	return letter && digit
}

// NormalizePathPattern replaces volatile path parts with stable placeholders.
func NormalizePathPattern(raw string) string {
	p := cleanPath(raw)
	if p == "" {
		return ""
	}
	p = markerToken.ReplaceAllString(p, "{marker}")
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if part == "" || part == "{marker}" {
			continue
		}
		switch {
		case uuidToken.MatchString(part), longHex.MatchString(part), mixedID(part):
			part = "{id}"
		case allDigits(part):
			part = "{num}"
		default:
			part = hexInside.ReplaceAllString(part, "{id}")
			part = digits.ReplaceAllString(part, "{num}")
		}
		parts[i] = part
	}
	return strings.Join(parts, "/")
}

// SuggestSignatures returns YAML drafts for suspicious paths not covered by rules.
func SuggestSignatures(events []Event, rules intel.Rules) []SignatureDraft {
	if len(events) == 0 {
		return nil
	}
	type group struct {
		campaign, pattern, phase string
		count                    int
	}
	groups := map[string]*group{}
	var keys []string
	for _, e := range events {
		raw := cleanPath(e.Path)
		if raw == "" {
			continue
		}
		if matchesSignaturePath(raw, rules.Paths) || isNoisePath(raw) {
			continue
		}
		pattern := NormalizePathPattern(raw)
		if pattern == "" {
			continue
		}
		phase := normalizePhase(e.Phase)
		key := e.ID + "\x00" + pattern
		g := groups[key]
		if g == nil {
			g = &group{campaign: e.ID, pattern: pattern, phase: phase}
			groups[key] = g
			keys = append(keys, key)
		}
		g.count++
		if phaseRank(phase) > phaseRank(g.phase) {
			g.phase = phase
		}
	}
	var drafts []SignatureDraft
	for _, key := range keys {
		g := groups[key]
		if g.count < 2 && g.phase == PhaseRecon {
			continue
		}
		campaign := g.campaign
		if campaign == "" {
			campaign = "bilinmiyor"
		}
		description := fmt.Sprintf("Kampanya %s: %d kez görüldü, faz: %s", campaign, g.count, g.phase)
		yaml := fmt.Sprintf("# %s\nversion: 1\npaths:\n  - %s\n", description, strconv.Quote(g.pattern))
		drafts = append(drafts, SignatureDraft{
			Campaign: g.campaign, Path: g.pattern, Count: g.count, Phase: g.phase,
			Description: description, YAML: yaml,
		})
	}
	slices.SortFunc(drafts, func(a, b SignatureDraft) int {
		if c := strings.Compare(a.Campaign, b.Campaign); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return drafts
}
