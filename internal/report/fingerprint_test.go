package report

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFingerprintAgentTable(t *testing.T) {
	for _, tc := range []struct {
		name string
		ua   string
	}{
		{"Claude Code", "Claude-Code/1.0.0"},
		{"Codex", "codex_cli_rs/0.20.0"},
		{"OpenCode", "OpenCode/0.5.0"},
		{"Cline", "Cline/3.2.0"},
		{"Cursor", "Cursor/0.45.11"},
		{"Gemini CLI", "GeminiCLI/0.1.0"},
		{"Copilot", "GitHubCopilot/1.0.0"},
		{"Aider", "aider/0.60.0"},
		{"Playwright", "Playwright/1.49.0"},
		{"Puppeteer", "Puppeteer/22.0.0"},
		{"LangChain", "langchain/0.1.0"},
		{"CrewAI", "crewai/0.30.0"},
		{"PentestGPT", "PentestGPT/1.0"},
		{"curl", "curl/8.5.0"},
		{"python-requests", "python-requests/2.31.0"},
		{"Go-http-client", "Go-http-client/1.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, score, evidence := Fingerprint(tc.ua, nil)
			if name != tc.name || score < 50 || score > 100 || len(evidence) == 0 {
				t.Fatalf("Fingerprint(%q) = %q, %d, %v; want %q with evidence", tc.ua, name, score, evidence, tc.name)
			}
		})
	}
}

func TestFingerprintHeaderBoostsScore(t *testing.T) {
	ua := "OpenCode/0.5.0"
	name, base, _ := Fingerprint(ua, nil)
	for _, headers := range []any{
		map[string]string{"X-OpenCode-Session": "abc"},
		map[string][]string{"X-OpenCode-Session": {"abc"}},
		http.Header{"X-OpenCode-Session": {"abc"}},
	} {
		gotName, gotScore, evidence := Fingerprint(ua, headers)
		if gotName != name || gotScore <= base || gotScore > 100 {
			t.Fatalf("Fingerprint with header = %q, %d, want %q > %d and <= 100", gotName, gotScore, name, base)
		}
		if !strings.Contains(strings.Join(evidence, " "), "x-opencode-session") {
			t.Fatalf("header evidence missing: %v", evidence)
		}
	}
}

func TestFingerprintUnknownAndHeaderOnly(t *testing.T) {
	if name, score, evidence := Fingerprint("Mozilla/5.0 (X11; Linux x86_64) Chrome/131.0", nil); name != "" || score != 0 || len(evidence) != 0 {
		t.Fatalf("unknown UA = %q, %d, %v", name, score, evidence)
	}
	name, score, evidence := Fingerprint("curl/8.5.0", map[string]string{"X-OpenCode-Session": "1"})
	if name != "curl" {
		t.Fatalf("curl with unrelated header = %q (%d, %v)", name, score, evidence)
	}
	if name, score, evidence := Fingerprint("Mozilla/5.0", map[string]string{"X-Codex-Session": "1"}); name != "Codex" || score <= 0 || len(evidence) == 0 {
		t.Fatalf("header-only = %q, %d, %v", name, score, evidence)
	}
}

func TestFingerprintConflictChoosesHighestScore(t *testing.T) {
	name, _, _ := Fingerprint("OpenCode/0.5.0 Claude-Code/1.0.0", nil)
	if name != "Claude Code" {
		t.Fatalf("conflicting UA picked %q, want Claude Code", name)
	}
	name, base, _ := Fingerprint("OpenCode/0.5.0", nil)
	gotName, gotScore, _ := Fingerprint("curl/8.5.0 OpenCode/0.5.0", nil)
	if gotName != name || gotScore != base {
		t.Fatalf("conflicting UA = %q (%d), want %q (%d)", gotName, gotScore, name, base)
	}
}

func TestFingerprintScoreCappedAt100(t *testing.T) {
	headers := map[string]string{
		"X-Claude-Code-Session":    "1",
		"X-Claude-Code-Session-Id": "2",
		"X-Claude-Code":            "3",
		"X-Claude-Cli":             "4",
	}
	name, score, _ := Fingerprint("Claude-Code/1.0.0", headers)
	if name != "Claude Code" || score != 100 {
		t.Fatalf("capped fingerprint = %q, %d; want Claude Code, 100", name, score)
	}
}

func TestCampaignKeepsHighestAgentScore(t *testing.T) {
	l := Open(t.TempDir(), Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id string, agent string, score int, offset int) {
		e := Event{At: base.Add(time.Duration(offset) * time.Second)}
		e.ID, e.Step, e.State = id, 1, "decoy"
		e.Agent, e.AgentScore = agent, score
		l.Add(e)
	}
	add("camp", "OpenCode", 60, 0)
	add("camp", "Cline", 80, 1)
	add("camp", "curl", 40, 2)
	add("low", "Aider", 40, 0)
	add("low", "Cline", 30, 1)
	l.Close()

	s, _ := l.Read("")
	camp := s.Campaigns["camp"]
	if camp == nil || camp.Agent != "Cline" || camp.AgentScore != 80 {
		t.Fatalf("camp agent = %+v", camp)
	}
	low := s.Campaigns["low"]
	if low == nil || low.Agent != "Aider" || low.AgentScore != 40 {
		t.Fatalf("low agent = %+v", low)
	}
}

func TestLegacyRecordWithoutAgentStaysCompatible(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	line, err := json.Marshal(map[string]any{
		"At": now, "ID": "old", "Step": 1, "State": "decoy", "Phase": "Keşif",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, now.Format(time.DateOnly)+".jsonl"), append(line, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	l := Open(dir, Alerts{})
	defer l.Close()
	s, _ := l.Read("")
	c := s.Campaigns["old"]
	if c == nil || c.Agent != "" || c.AgentScore != 0 {
		t.Fatalf("legacy agent fields = %+v", c)
	}
	// Ensure JSON serialization remains readable for old and new records.
	if b, err := json.Marshal(c); err != nil || slices.Contains([]string{"error"}, string(b)) || !strings.Contains(string(b), `"Requests"`) {
		t.Fatalf("campaign json = %s (%v)", b, err)
	}
}

func TestObserveAgentBadgeSurvivesRead(t *testing.T) {
	l := Open(t.TempDir(), Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id, agent string, score int, step int) {
		e := Event{At: base}
		e.ID, e.Step, e.State = id, step, "observe"
		e.Agent, e.AgentScore = agent, score
		l.Add(e)
	}
	add("open", "OpenCode", 80, 0)
	add("curl", "curl", 40, 0)
	l.Close()

	s, _ := l.Read("")
	if c := s.Campaigns["open"]; c == nil || c.Agent != "OpenCode" || c.AgentScore != 80 {
		t.Fatalf("badge-scoring agent campaign lost on read: %+v", c)
	}
	if c := s.Campaigns["curl"]; c != nil {
		t.Fatalf("low-score agent campaign should stay hidden: %+v", c)
	}
}

func TestLegacyObserveLineWithoutAgentStillReadsDecoyTotals(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	legacy, err := json.Marshal(map[string]any{
		"At": now.Add(-time.Minute), "ID": "old", "Step": 0, "State": "observe", "Phase": "Keşif",
	})
	if err != nil {
		t.Fatal(err)
	}
	current, err := json.Marshal(map[string]any{
		"At": now, "ID": "old", "Step": 1, "State": "decoy", "Phase": "Keşif",
	})
	if err != nil {
		t.Fatal(err)
	}
	body := append(append(legacy, '\n'), append(current, '\n')...)
	if err := os.WriteFile(filepath.Join(dir, now.Format(time.DateOnly)+".jsonl"), body, 0600); err != nil {
		t.Fatal(err)
	}
	l := Open(dir, Alerts{})
	defer l.Close()
	s, _ := l.Read("")
	c := s.Campaigns["old"]
	if c == nil || c.Requests != 2 || c.Diverted != 1 || c.Agent != "" || c.AgentScore != 0 {
		t.Fatalf("legacy campaign = %+v", c)
	}
}
