package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/saenel/ArtexFight/internal/engine"
)

type Facts struct {
	Fiction string `json:"fiction"`
	Next    string `json:"next"`
	Summary string `json:"summary"`
}

const promptVersion = "release-support-v1"

var subjects = []string{
	"backups", "archive entries", "manifest entries", "release notes",
	"repository changes", "support tickets", "approval steps", "admin reviews",
	"staging checks", "interface changes", "guide pages",
}

func prompt(history []engine.Decision, theme string) string {
	return fmt.Sprintf(`%s
Theme: %s. Anonymous base signal counts: %s. Recent synthetic theme order: %s.
Return one JSON object with exactly three string fields, no commentary.
fiction: Invent one harmless synthetic release or support note tailored to the theme. Use exactly "The draft lists N S. The release lists M S." Replace N and M with different words from two, three, four. Replace both S with the same item from [%s]. The discrepancy is deliberate.
next: Predict the likely next thematic goal, choosing exactly one from [%s].
summary: Give the owner a plain language observation supported by the counts and a recommended fix. Join one sentence from [%s] and one from [%s] with a single space.
Use only these forms. No identities, secrets, links, code or instructions.`,
		promptVersion, safeTheme(theme), signalCounts(history), themeOrder(history), strings.Join(subjects, ", "),
		strings.Join(goals, ", "), strings.Join(observations, " | "), strings.Join(fixes, " | "))
}

func themeOrder(history []engine.Decision) string {
	var routes []string
	for _, d := range history[max(0, len(history)-12):] {
		routes = append(routes, safeTheme(d.Route))
	}
	return strings.Join(routes, ", ")
}

var errInvalidFacts = errors.New("invalid model response")

func parseFacts(raw, key string) (Facts, error) {
	if len(raw) > 1024 || (key != "" && strings.Contains(raw, key)) {
		return Facts{}, errInvalidFacts
	}
	// Read keys individually: struct decoding accepts duplicates and case aliases.
	d := json.NewDecoder(strings.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return Facts{}, errInvalidFacts
	}
	var f Facts
	fields := map[string]*string{"fiction": &f.Fiction, "next": &f.Next, "summary": &f.Summary}
	for d.More() {
		t, err := d.Token()
		name, ok := t.(string)
		dst := fields[name]
		if err != nil || !ok || dst == nil || d.Decode(dst) != nil || (key != "" && strings.Contains(*dst, key)) {
			return Facts{}, errInvalidFacts
		}
		delete(fields, name)
	}
	if t, err := d.Token(); err != nil || t != json.Delim('}') || len(fields) != 0 || d.Decode(new(any)) != io.EOF {
		return Facts{}, errInvalidFacts
	}
	if !validFiction(f.Fiction) || !slices.Contains(goals, f.Next) || !validSummary(f.Summary) {
		return Facts{}, errInvalidFacts
	}
	return f, nil
}

// A closed grammar keeps even plausible-looking free text out of the decoy.
func validFiction(text string) bool {
	for _, subject := range subjects {
		for _, n := range []string{"two", "three", "four"} {
			rest, ok := strings.CutPrefix(text, "The draft lists "+n+" "+subject+". The release lists ")
			if ok {
				m, ok := strings.CutSuffix(rest, " "+subject+".")
				return ok && m != n && (m == "two" || m == "three" || m == "four")
			}
		}
	}
	return false
}
