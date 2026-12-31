package llm

import (
	"slices"
	"strings"
)

var observations = []string{
	"The pattern is unclear.",
	"Repeated requests were observed.",
	"Requests reached sensitive pages.",
	"Several sign in attempts failed.",
	"Requests covered many different pages.",
	"Requests changed after errors.",
	"Requests showed signs of automation.",
	"A decoy link was followed.",
}

var fixes = []string{
	"An access review is recommended.",
	"Private pages should require sign in.",
	"Repeated sign in attempts should be limited.",
	"Request limits could reduce automated traffic.",
	"Private files should be kept outside public folders.",
}

func validSummary(text string) bool {
	for _, observation := range observations {
		if fix, ok := strings.CutPrefix(text, observation+" "); ok {
			return slices.Contains(fixes, fix)
		}
	}
	return false
}
