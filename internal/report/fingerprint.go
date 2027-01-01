package report

import (
	"net/http"
	"strings"
)

type agentSignature struct {
	Name        string
	UAPatterns  []string
	Headers     []string
	UAScore     int
	HeaderScore int
}

// agentSignatures is intentionally small and deterministic: only UA
// substrings and header names are inspected, never header values or secrets.
var agentSignatures = []agentSignature{
	{
		Name:        "Claude Code",
		UAPatterns:  []string{"claude-code", "claude-cli", "claude code", "claude/"},
		Headers:     []string{"x-claude-code-session", "x-claude-code-session-id", "x-claude-code", "x-claude-cli", "x-claude-code-version"},
		UAScore:     85,
		HeaderScore: 15,
	},
	{
		Name:        "Codex",
		UAPatterns:  []string{"codex_cli_rs", "openai-codex", "codex-cli", "codex/", "codex "},
		Headers:     []string{"x-codex-session", "x-codex-session-id", "x-codex-client", "x-codex", "x-openai-codex"},
		UAScore:     85,
		HeaderScore: 15,
	},
	{
		Name:        "OpenCode",
		UAPatterns:  []string{"opencode", "open-code", "open code"},
		Headers:     []string{"x-opencode-session", "x-opencode-session-id", "x-opencode-client", "x-opencode", "x-open-code-session"},
		UAScore:     80,
		HeaderScore: 20,
	},
	{
		Name:        "Cline",
		UAPatterns:  []string{"cline"},
		Headers:     []string{"x-cline-session", "x-cline-task", "x-cline-client", "x-cline"},
		UAScore:     80,
		HeaderScore: 20,
	},
	{
		Name:        "Cursor",
		UAPatterns:  []string{"cursor"},
		Headers:     []string{"x-cursor-session", "x-cursor-version", "x-cursor-client", "x-cursor"},
		UAScore:     80,
		HeaderScore: 20,
	},
	{
		Name:        "Gemini CLI",
		UAPatterns:  []string{"gemini-cli", "geminicli", "gemini cli", "gemini/"},
		Headers:     []string{"x-gemini-cli-session", "x-gemini-cli", "x-gemini-session", "x-geminicli"},
		UAScore:     85,
		HeaderScore: 15,
	},
	{
		Name:        "Copilot",
		UAPatterns:  []string{"githubcopilot", "github-copilot", "copilot"},
		Headers:     []string{"x-copilot-session", "x-copilot", "x-copilot-client", "copilot-integration-id", "x-github-copilot"},
		UAScore:     80,
		HeaderScore: 20,
	},
	{
		Name:        "Aider",
		UAPatterns:  []string{"aider"},
		Headers:     []string{"x-aider-session", "x-aider-version", "x-aider"},
		UAScore:     80,
		HeaderScore: 20,
	},
	{
		Name:        "Playwright",
		UAPatterns:  []string{"playwright"},
		Headers:     []string{"x-playwright-session", "x-playwright-test", "x-playwright"},
		UAScore:     78,
		HeaderScore: 22,
	},
	{
		Name:        "Puppeteer",
		UAPatterns:  []string{"puppeteer", "headlesschrome"},
		Headers:     []string{"x-puppeteer-session", "x-puppeteer"},
		UAScore:     78,
		HeaderScore: 22,
	},
	{
		Name:        "LangChain",
		UAPatterns:  []string{"langchain", "langchainjs", "langsmith"},
		Headers:     []string{"x-langchain-session", "x-langchain-client", "x-langchain", "x-langsmith-session"},
		UAScore:     78,
		HeaderScore: 22,
	},
	{
		Name:        "CrewAI",
		UAPatterns:  []string{"crewai", "crew-ai", "crew ai"},
		Headers:     []string{"x-crewai-session", "x-crewai", "x-crew-ai"},
		UAScore:     78,
		HeaderScore: 22,
	},
	{
		Name:        "PentestGPT",
		UAPatterns:  []string{"pentestgpt", "pentest-gpt", "pentest gpt"},
		Headers:     []string{"x-pentestgpt-session", "x-pentestgpt", "x-pentest-gpt"},
		UAScore:     85,
		HeaderScore: 15,
	},
	{
		Name:        "PentestAgent",
		UAPatterns:  []string{"pentestagent", "pentest-agent", "pentest agent", "autopentest", "auto-pentest", "pentest-ai"},
		Headers:     []string{"x-pentest-agent-session", "x-pentest-agent", "x-pentestagent", "x-autopentest"},
		UAScore:     80,
		HeaderScore: 20,
	},
	{
		Name:       "curl",
		UAPatterns: []string{"curl/"},
		UAScore:    70,
	},
	{
		Name:       "python-requests",
		UAPatterns: []string{"python-requests", "python_requests", "python requests"},
		UAScore:    70,
	},
	{
		Name:       "Go-http-client",
		UAPatterns: []string{"go-http-client"},
		UAScore:    70,
	},
}

// Fingerprint estimates the likely agent from the User-Agent and request
// headers. headers may be map[string]string, map[string][]string, http.Header
// or nil. Unknown traffic yields ("", 0, nil). Evidence contains only matched
// UA tokens and header names, never raw header values.
func Fingerprint(userAgent string, headers any) (string, int, []string) {
	ua := strings.ToLower(userAgent)
	present := fingerprintHeaders(headers)
	bestName, bestScore := "", 0
	var bestEvidence []string
	for _, sig := range agentSignatures {
		var evidence []string
		uaMatch, headerMatch := false, false
		for _, pattern := range sig.UAPatterns {
			if pattern != "" && strings.Contains(ua, pattern) {
				uaMatch = true
				evidence = append(evidence, "ua:"+pattern)
			}
		}
		for _, header := range sig.Headers {
			if present[header] {
				headerMatch = true
				evidence = append(evidence, "header:"+header)
			}
		}
		if !uaMatch && !headerMatch {
			continue
		}
		score := 0
		if uaMatch {
			score += sig.UAScore
		}
		if headerMatch {
			score += sig.HeaderScore
		}
		score = min(100, score)
		if score > bestScore {
			bestName, bestScore, bestEvidence = sig.Name, score, evidence
		}
	}
	if bestScore == 0 {
		return "", 0, nil
	}
	return bestName, bestScore, bestEvidence
}

func fingerprintHeaders(headers any) map[string]bool {
	out := map[string]bool{}
	add := func(name string, values ...string) {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			return
		}
		if len(values) == 0 {
			out[name] = true
			return
		}
		for _, value := range values {
			if strings.TrimSpace(value) != "" {
				out[name] = true
				return
			}
		}
	}
	switch h := headers.(type) {
	case nil:
	case http.Header:
		for name, values := range h {
			add(name, values...)
		}
	case map[string]string:
		for name, value := range h {
			add(name, value)
		}
	case map[string][]string:
		for name, values := range h {
			add(name, values...)
		}
	case map[string]any:
		for name, value := range h {
			switch v := value.(type) {
			case string:
				add(name, v)
			case []string:
				add(name, v...)
			case []any:
				values := make([]string, 0, len(v))
				for _, item := range v {
					if s, ok := item.(string); ok {
						values = append(values, s)
					}
				}
				add(name, values...)
			}
		}
	}
	return out
}
