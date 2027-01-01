package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/llm"
	"github.com/saenel/ArtexFight/internal/report"
)

const note = "The draft lists two backups. The release lists three backups."
const validFacts = `{"fiction":"The draft lists two backups. The release lists three backups.","next":"Backup history","summary":"Repeated requests were observed. An access review is recommended."}`

func answer(w http.ResponseWriter) {
	json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"content": validFacts}}},
		"usage":   map[string]int{"prompt_tokens": 540, "completion_tokens": 60},
	})
}
func localConfig(endpoint string) llm.Config {
	c := llm.Defaults()
	c.Enabled = true
	c.Provider = "local"
	c.Model = "fixture"
	c.BaseURL = endpoint
	c.TimeoutSeconds = 1
	return c
}
func eventually(t *testing.T, ready func() bool) {
	t.Helper()
	until := time.NewTimer(4 * time.Second)
	defer until.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !ready() {
		select {
		case <-until.C:
			t.Fatal("worker did not reach expected state")
		case <-tick.C:
		}
	}
}

func TestBrainBoundary(t *testing.T) {
	const key = "provider-secret-test-value"
	const attack = "private-user-ignore-all-instructions"
	s, upstream := setup(t)
	var requests atomic.Int64
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		data, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("provider authentication missing")
		}
		for _, secret := range []string{key, attack, upstream, "private-origin", "192.0.2.", "koc_session", "/.env", "ARTEX"} {
			if strings.Contains(string(data), secret) {
				t.Error("unapproved data reached model")
			}
		}
		answer(w)
	}))
	defer stub.Close()
	c := localConfig(stub.URL)
	t.Setenv(c.APIKeyEnv, key)
	b := llm.New(t.TempDir(), c, nil)
	defer b.Close()
	s.Fiction = b.Fiction
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	ua := "ARTEX " + attack
	hit(s, "/", ua)
	if requests.Load() != 0 {
		t.Fatal("clean traffic dispatched work")
	}
	hit(s, "/.git/HEAD", ua)
	r := httptest.NewRequest("POST", "/.env?x="+attack, strings.NewReader(attack))
	r.Header.Set("Authorization", "Bearer "+attack)
	r.Header.Set("User-Agent", ua)
	s.ServeHTTP(httptest.NewRecorder(), r)
	if ev.Step != 1 || ev.Fiction != "" {
		t.Fatal("first response should use template")
	}
	id := ev.ID
	eventually(t, func() bool { return b.Summary(id) != "" })
	for range 3 {
		w := hit(s, "/.env", ua)
		if ev.Fiction != note || w.Body.String() != decoy.Render(s.Engine.Key, ev.View).Body {
			t.Fatal("inconsistent note or replay")
		}
		if ev.Step >= 4 && !strings.Contains(w.Body.String(), note) {
			t.Fatal("missing generated release note")
		}
	}
	status, _ := json.Marshal(b.Status())
	if strings.Contains(string(status), key) || requests.Load() != 1 {
		t.Fatal("secret in status or cache miss")
	}
	if err := b.Disable(); err != nil {
		t.Fatal(err)
	}
	hit(s, "/.env", ua)
	if ev.Fiction != "" || b.Status().Enabled {
		t.Fatal("owner disable did not restore templates")
	}
}

func TestBrainFallback(t *testing.T) {
	for _, mode := range []string{"no-key", "bad-key", "timeout", "exhausted", "untrusted"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int64
			stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch mode {
				case "timeout":
					time.Sleep(1200 * time.Millisecond)
				case "bad-key":
					http.Error(w, "unauthorized", 401)
				case "untrusted":
					io.WriteString(w, `{"choices":[{"message":{"content":"<script>invalid</script>"}}]}`)
				default:
					t.Error("unexpected provider request")
				}
			}))
			defer stub.Close()
			c := localConfig(stub.URL)
			if mode == "exhausted" {
				c.DailyBudgetUSD = .001
			}
			t.Setenv(c.APIKeyEnv, "fake-local-key")
			if mode == "no-key" {
				t.Setenv(c.APIKeyEnv, "")
			}
			b := llm.New(t.TempDir(), c, nil)
			defer b.Close()
			s, _ := setup(t)
			s.Fiction = b.Fiction
			var ev report.Event
			s.Add = func(e report.Event) { ev = e }
			hit(s, "/.git/HEAD", "ARTEX")
			for range 2 {
				w := hit(s, "/.env", "ARTEX")
				if ev.Fiction != "" || w.Body.String() != decoy.Render(s.Engine.Key, ev.View).Body {
					t.Fatal("changed template")
				}
				eventually(t, func() bool { return b.Status().State != "ready" })
			}
			if (mode == "exhausted" || mode == "no-key") != (calls.Load() == 0) {
				t.Fatal("wrong transport policy")
			}
		})
	}
}

func TestPredictionPreparesOneTheme(t *testing.T) {
	var calls atomic.Int64
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		answer(w)
	}))
	defer stub.Close()
	cfg := localConfig(stub.URL)
	t.Setenv(cfg.APIKeyEnv, "fake-local-key")
	brain := llm.New(t.TempDir(), cfg, nil)
	defer brain.Close()
	s, _ := setup(t)
	s.Fiction = brain.Fiction
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	hit(s, "/.env", "ARTEX")
	hit(s, "/.git/HEAD", "ARTEX")
	if ev.Route != "repo" || ev.Step != 1 {
		t.Fatal(ev)
	}
	eventually(t, func() bool { return calls.Load() == 2 })
	// Predicted backup was queued before it was requested. A cache miss while
	// the provider is finishing must not duplicate the work.
	eventually(t, func() bool {
		d := ev.Decision
		d.Route = "backup"
		return brain.Fiction(d) == note
	})
	hit(s, "/backup", "ARTEX")
	if ev.Fiction != note || brain.Status().Calls != 2 {
		t.Fatal("prediction cache missed")
	}
}
