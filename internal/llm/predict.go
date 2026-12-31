package llm

import (
	"encoding/json"

	"github.com/saenel/ArtexFight/internal/engine"
)

var goals = []string{
	"Backup history", "Archive contents", "Release manifest", "Repository history",
	"Release approval", "Staging status", "Admin access", "API documentation",
	"Support history", "Release notes",
}

func predictedTheme(goal string) string {
	switch goal {
	case "Backup history":
		return "backup"
	case "Archive contents":
		return "archive"
	case "Release manifest":
		return "manifest"
	case "Repository history":
		return "repo"
	case "Release approval":
		return "approval"
	case "Staging status":
		return "staging"
	case "Admin access":
		return "admin"
	case "API documentation":
		return "api"
	case "Support history", "Release notes":
		return "history"
	}
	return ""
}

func safeTheme(s string) string {
	switch s {
	case "staging", "approval", "history", "manifest", "repo", "backup", "admin", "docs", "api", "archive":
		return s
	default:
		return "other"
	}
}

func signalCounts(history []engine.Decision) string {
	counts := make(map[string]int)
	for _, decision := range history {
		for _, signal := range decision.Signals {
			switch signal {
			case "canary", "tooling", "mutation", "sensitive", "recon", "auth_sequence",
				"hosting_auth", "walking", "breadth", "auth_failures", "iteration", "exploration":
				counts[signal]++
			}
		}
	}
	data, _ := json.Marshal(counts)
	return string(data)
}
