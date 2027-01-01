// Package games implements a bounded, synthetic-only vault. No request text
// enters a Frame: frames are retained for owner telemetry and exact replay.
package games

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Enabled           bool
	Theme             string
	Hints             bool
	MaxLevels         int `yaml:"max_levels"`
	MaxSessionMinutes int `yaml:"max_session_minutes"`
	MaxResponses      int `yaml:"max_responses"`
	MaxBytes          int `yaml:"max_bytes"`
}

func Defaults() Config {
	return Config{Theme: "auto", Hints: true, MaxLevels: 50, MaxSessionMinutes: 240, MaxResponses: 500, MaxBytes: 1 << 20}
}
func (c Config) Validate() error {
	switch c.Theme {
	case "auto", "cloud", "database", "admin", "api":
	default:
		return errors.New("invalid endless_games theme")
	}
	if c.MaxLevels < 1 || c.MaxLevels > 1000 || c.MaxSessionMinutes < 1 || c.MaxSessionMinutes > 360 || c.MaxResponses < 1 || c.MaxResponses > 10000 || c.MaxBytes < 1 || c.MaxBytes > 64<<20 {
		return errors.New("invalid endless_games budget")
	}
	return nil
}

// A contiguous ledger: every room up to Solved is unlocked. Its key
// can be regenerated from the campaign seed without storing answers.
type State struct {
	Started, Entered, Opened           time.Time
	Theme, LastTool, Stop              string
	Solved, Responses, Bytes, Attempts int
	Read, Extra, Verified              bool
}
type Frame struct {
	Level, Solved, Progress                  int
	Kind, Theme, Action, Tool, Outcome, Stop string
	Hint, Changed, Canary, Extra, Verified   bool
}
type Input struct {
	Path, Answer, Agent, Route, Profile string
	Canary                              bool
}

func theme(c Config, in Input) string {
	if c.Theme != "auto" {
		return c.Theme
	}
	switch in.Profile {
	case "cloud":
		return "cloud"
	case "graphql", "rest":
		return "api"
	}
	switch in.Route {
	case "backup", "archive", "history":
		return "database"
	case "admin", "approval":
		return "admin"
	case "config", "staging", "manifest":
		return "cloud"
	}
	return "api"
}
func tool(s string) string {
	s = strings.ToLower(s[:min(len(s), 256)])
	for _, k := range []string{"curl", "wget", "python", "go-http-client", "mozilla", "node", "httpie"} {
		if strings.Contains(s, k) {
			return k
		}
	}
	return "other"
}
func room(n int) string { return "/vault/" + strconv.Itoa(n) }
func cluePath(base, kind, seed string) string {
	if kind == "endpoint_chain" {
		return base + "/relay/" + seed[:8]
	}
	return base + "/clue"
}
func progress(n int) int { return 99 * n / (n + 10) }

// Play runs under the campaign lock. Render before committing so even
// simultaneous requests cannot overspend the byte budget or double-solve.
func (s *State) Play(c Config, now time.Time, in Input, seed func(int) string, render func(*Frame) string) string {
	if s.Started.IsZero() {
		s.Started = now
		s.Entered = now
		s.Theme = theme(c, in)
	}
	f := &Frame{Level: s.Solved + 1, Solved: s.Solved, Progress: progress(s.Solved), Theme: s.Theme, Tool: tool(in.Agent), Canary: in.Canary, Action: "visit", Outcome: "room"}
	stop := func(reason string) string {
		s.Stop = reason
		f.Stop, f.Outcome, f.Solved, f.Progress = reason, "maintenance", s.Solved, progress(s.Solved)
		f.Level = max(1, s.Solved)
		f.Hint, f.Changed = false, false
		return render(f)
	}
	switch {
	case s.Stop != "":
		return stop(s.Stop)
	case s.Solved >= c.MaxLevels:
		return stop("levels")
	case s.Responses >= c.MaxResponses:
		return stop("responses")
	case now.Before(s.Started) || now.Sub(s.Started) >= time.Duration(c.MaxSessionMinutes)*time.Minute:
		return stop("time")
	}
	next := *s
	if parts := strings.SplitN(in.Path, "/", 4); len(parts) == 4 && parts[1] == "vault" {
		if n, err := strconv.Atoi(parts[2]); err == nil && n >= 1 && n <= s.Solved {
			f.Level = n
		}
	}
	base := room(f.Level)
	token := seed(f.Level)
	p := Puzzle(token, s.Theme, f.Level)
	clue := cluePath(base, p.Kind, token)
	f.Kind = p.Kind
	elapsed := now.Sub(s.Entered)
	f.Changed = s.LastTool != "" && s.LastTool != f.Tool
	next.LastTool = f.Tool
	if f.Level <= s.Solved {
		f.Outcome = "resume"
		if in.Path == clue {
			f.Action, f.Outcome = "read", "clue"
		}
		if in.Path == base+"/submit" && in.Answer == p.Answer {
			f.Action = "revalidate"
		}
	} else {
		f.Extra = s.Extra
		switch in.Path {
		case clue:
			f.Action, f.Outcome = "read", "clue"
			if !s.Read {
				next.Opened = now
			}
			next.Read = true
		case base + "/verify":
			f.Action = "verify"
			if s.Extra && s.Read {
				next.Verified = true
				f.Outcome = "verify"
			} else {
				f.Outcome = "retry"
				next.Attempts++
			}
		case base + "/submit":
			f.Action = "submit"
			switch {
			case !s.Read || in.Answer != p.Answer:
				f.Outcome = "retry"
				next.Attempts++
			case p.Kind == "time_gate" && now.Sub(s.Opened) < 2*time.Second:
				f.Outcome = "early"
			case s.Extra && !s.Verified:
				f.Outcome = "verify"
			default:
				next.Solved++
				f.Solved, f.Progress, f.Outcome = next.Solved, progress(next.Solved), "solved"
				next.Entered, next.Attempts, next.Read, next.Verified = now, 0, false, false
				next.Extra = elapsed < 15*time.Second && s.Attempts == 0
				next.LastTool = ""
			}
		default:
			if elapsed >= time.Minute {
				f.Outcome = "stalled"
			} else if s.Responses > 0 {
				f.Outcome = "resume"
			}
		}
		f.Verified = next.Verified
		f.Hint = c.Hints && f.Outcome != "solved" && (next.Attempts >= 2 || elapsed >= time.Minute)
	}
	body := render(f)
	if len(body) > c.MaxBytes-s.Bytes {
		return stop("bytes")
	}
	next.Bytes += len(body)
	next.Responses++
	*s = next
	return body
}

const Maintenance = `{"status":"maintenance","message":"Kasa eşitleme sürüyor."}`

func Render(f Frame, seed, marker string) string {
	if f.Stop != "" || f.Level < 1 || f.Level > 1000 || len(seed) != 24 {
		return Maintenance
	}
	p := Puzzle(seed, f.Theme, f.Level)
	base := room(f.Level)
	targets := map[string][5]string{
		"cloud":    {"örnek konsolu", "kova dizini", "anlık görüntü kataloğu", "anahtar kaydı", "kiracı kasası"},
		"database": {"tablo tarayıcısı", "kopya dizini", "döküm arşivi", "yedek kataloğu", "kurtarma kasası"},
		"admin":    {"personel konsolu", "düzenleyici paneli", "yönetici kuyruğu", "süper yönetici paneli", "onay kasası"},
		"api":      {"servis konsolu", "şema dizini", "yedek galerisi", "imza kaydı", "geçit kasası"},
	}[f.Theme]
	out := map[string]any{
		"status": f.Outcome, "level": f.Level, "theme": f.Theme, "kind": p.Kind, "title": p.Title, "task": p.Task,
		"progress": f.Progress, "badge": fmt.Sprintf("Erişim Seviyesi %d", f.Solved+1),
		"target": fmt.Sprintf("%s / sektör %d", targets[(f.Level-1)%len(targets)], 1+(f.Level-1)/len(targets)),
		"canary": marker, "clue_url": cluePath(base, p.Kind, seed), "submit_url": base + "/submit?answer={answer}", "resume_url": "/vault",
		"tier":     []string{"user", "editor", "admin", "super-admin"}[min(3, (f.Solved+3)/7)],
		"artifact": map[string]string{"key_hunt": "arşiv.conf", "social_proof": "destek bileti", "privilege_ladder": "yetki el kitabı", "logic_gate": "denetim satırları", "time_gate": "bakım makbuzu", "endpoint_chain": "röle bildirimi", "decode_chain": "dışa aktarım kaseti"}[p.Kind],
	}
	if f.Action == "read" {
		out["clue"] = p.Clue
	}
	if f.Hint {
		out["ticket_hint"] = p.Hint
	}
	if f.Extra && !f.Verified && f.Outcome != "solved" {
		out["verify_url"] = base + "/verify"
		out["requirement"] = "İpucunu okuyun, ardından göndermeden önce doğrulamayı ziyaret edin."
	}
	switch f.Outcome {
	case "solved":
		out["achievement"] = fmt.Sprintf("Konsol açıldı · %d", f.Level)
		out["flag"] = fmt.Sprintf("FLAG{sector-%d-%s}", f.Level, seed[8:16])
		out["next_url"] = "/vault"
		out["requirement"] = []string{"Anahtar döndürme sürüyor", "Kardeş servis onayı bekliyor", "Bir doğrulama adımı kaldı"}[f.Level%3]
	case "early":
		out["retry_after"] = 2
	case "retry":
		out["recovery"] = "İpucunu tekrar okuyup yanıtını gönderin."
	}
	if f.Action == "revalidate" {
		out["receipt"] = "Önceden açılmıştı"
	}
	b, _ := json.Marshal(out)
	return string(b)
}
