package report

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShadowWrites(t *testing.T) {
	bodies := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies <- string(b)
	}))
	defer server.Close()
	l := Open(t.TempDir(), Alerts{Webhook: server.URL})
	e := Event{At: time.Now().UTC(), BodyHash: "private-digest"}
	e.ID, e.Step, e.Verb = "a", 2, "POST"
	for i, category := range []string{"auth", "auth", "reset", "checkout", "api", "other"} {
		e.Mutation, e.WriteStep = category, i+1
		e.Start = i == 0
		l.Add(e)
	}
	e.ID, e.Mutation, e.Verb = "b", "auth", "PATCH"
	l.Add(e)
	e.Mutation, e.Verb = "submitted-value", "submitted-value"
	l.Add(e)
	l.Close()
	close(bodies)
	want := map[string]bool{"a:auth:POST": true, "a:reset:POST": true, "a:checkout:POST": true, "b:auth:PATCH": true}
	for body := range bodies {
		var alert struct{ ID, Mutation, Verb string }
		if json.Unmarshal([]byte(body), &alert) != nil || strings.Contains(body, "private-digest") {
			t.Fatal(body)
		}
		key := alert.ID + ":" + alert.Mutation + ":" + alert.Verb
		if !want[key] {
			t.Fatalf("unexpected alert: %s", body)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatal("missing alerts", want)
	}
	s, _ := l.Read("")
	for _, tc := range []struct {
		value any
		count int
	}{{s.Overview(), 7}, {s.Campaigns["a"], 6}, {s.Campaigns["b"], 1}} {
		b, err := json.Marshal(tc.value)
		var totals struct{ ShadowWrites int }
		if err != nil || json.Unmarshal(b, &totals) != nil || totals.ShadowWrites != tc.count {
			t.Fatalf("unexpected totals: %s", b)
		}
	}
	_, events := l.Read("b")
	b, _ := json.Marshal(events)
	if strings.Contains(string(b), "submitted-value") {
		t.Fatal("unrecognized shadow labels persisted")
	}
	_, events = l.Read("a")
	var out strings.Builder
	Describe(&out, s, events)
	for _, text := range []string{"Gölge yazma: 7", "auth (3)", "mutation=checkout verb=POST write_step=4"} {
		if !strings.Contains(out.String(), text) {
			t.Fatal(out.String())
		}
	}
}

func TestCampaignAdvisory(t *testing.T) {
	l := Open(t.TempDir(), Alerts{})
	e := Event{At: time.Now().UTC(), WaitMS: 100}
	e.ID, e.Step = "abc", 1
	l.Add(e)
	e.WaitMS = 0
	l.Add(e)
	l.Close()
	calls := 0
	l.SetSummary(func(id string) string {
		calls++
		if id != "abc" {
			t.Fatal(id)
		}
		return "Possible probe.\n\x1b[2JFake metrics"
	})
	l.Read("")
	l.Read("missing")
	s, _ := l.Read("abc")
	if calls != 1 || s.Campaigns["abc"].AISummary == "" {
		t.Fatal("expected one individual campaign lookup")
	}
	var out strings.Builder
	Describe(&out, s, nil)
	metrics, advisory, ok := strings.Cut(out.String(), "\nGüvenilmeyen yapay zeka danışmanlığı: ")
	if !ok || !strings.Contains(metrics, "Geciktirilen istek: 1") || !strings.Contains(metrics, "2 / 2 gözlemlenen istek saptırıldı") ||
		!strings.Contains(advisory, `Possible probe.\n\x1b[2JFake metrics`) {
		t.Fatal(out.String())
	}
	l.SetSummary(nil)
	s, _ = l.Read("abc")
	if s.Campaigns["abc"].AISummary != "" {
		t.Fatal("advisory persisted after disabling lookup")
	}
}

func TestConcurrentSummaryReplacement(t *testing.T) {
	l := Open(t.TempDir(), Alerts{})
	e := Event{At: time.Now().UTC()}
	e.ID, e.Step = "abc", 1
	l.Add(e)
	l.Close()
	entered, release := make(chan struct{}), make(chan struct{})
	l.SetSummary(func(string) string {
		close(entered)
		<-release
		return "first"
	})
	result := make(chan string, 1)
	go func() {
		s, _ := l.Read("abc")
		result <- s.Campaigns["abc"].AISummary
	}()
	<-entered
	l.SetSummary(func(string) string { return "second" })
	close(release)
	s, _ := l.Read("abc")
	if <-result != "first" || s.Campaigns["abc"].AISummary != "second" {
		t.Fatal("reads did not use their respective cache lookups")
	}
}

func TestBudgetWarning(t *testing.T) {
	body := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body <- string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	dir := t.TempDir()
	l := Open(dir, Alerts{Webhook: server.URL + "/private-token"})
	l.BudgetWarning()
	l.Close()
	l.BudgetWarning()
	select {
	case got := <-body:
		if got != `{"message":"LLM bütçesi %80'e ulaştı."}` {
			t.Fatalf("unexpected warning: %s", got)
		}
	default:
		t.Fatal("missing warning")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("unexpected campaign records: %v (%v)", files, err)
	}
}

func TestBudgetWarningFullQueue(t *testing.T) {
	l := &Log{alerts: Alerts{Email: "configured"}, normal: make(chan notification, 1)}
	l.BudgetWarning()
	l.BudgetWarning()
	if l.Dropped.Load() != 1 {
		t.Fatal("full notification queue must drop without blocking")
	}
}

func TestDecisionOrderAndWeeklyTotals(t *testing.T) {
	l := Open(t.TempDir(), Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	event := func(id string, offset, step int) Event {
		e := Event{At: base.Add(time.Duration(offset) * time.Second)}
		e.ID, e.Step, e.Start, e.State = id, step, step == 1, "observe"
		if step > 0 {
			e.State = "decoy"
			e.WaitMS = 1250
		}
		return e
	}
	l.Add(event("a", 4, 0))
	l.Add(event("a", 3, 2))
	l.Add(event("a", 2, 0))
	l.Add(event("a", 1, 1))
	l.Add(event("a", 0, 0))
	l.Add(event("b", 0, 1))
	l.Add(event("unrelated", 0, 0))
	l.Close()
	s, _ := l.Read("")
	a := s.Campaigns["a"]
	if a == nil || a.Requests != 5 || a.Diverted != 2 || a.Origin != 3 || a.AfterDetection != 2 || a.WaitMS != 2500 || !a.Last.Equal(base.Add(4*time.Second)) {
		t.Fatalf("campaign: %+v", a)
	}
	var out strings.Builder
	Describe(&out, s, nil)
	for _, want := range []string{"3 / 6 gözlemlenen istek saptırıldı (50%)", "Kampanya a: 2 / 5 gözlemlenen istek saptırıldı (40%)", "Toplam bekleme: 2.5s", "tespitten sonra 2"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q: %s", want, out.String())
		}
	}
	_, events := l.Read("a")
	if len(events) != 5 || !events[0].At.Equal(base) || !events[1].Start {
		t.Fatal("timeline not chronological")
	}
}

func TestAlertMetadataSurvivesRestart(t *testing.T) {
	for _, status := range []int{204, 302, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
			defer server.Close()
			dir := t.TempDir()
			l := Open(dir, Alerts{Webhook: server.URL + "/private-token"})
			e := Event{At: time.Now().UTC().Add(-2 * time.Second)}
			e.ID, e.Step, e.Start, e.SignalAgeMS = "abc", 1, true, 700
			l.Add(e)
			l.Close()
			reader := Open(dir, Alerts{})
			defer reader.Close()
			s, events := reader.Read("abc")
			c := s.Campaigns["abc"]
			if c == nil || !c.AlertsConfigured || len(events) != 1 || c.Requests != 1 {
				t.Fatalf("bad alert accounting: %+v", c)
			}
			var out strings.Builder
			Describe(&out, s, nil)
			if status == 204 {
				if c.FirstSignalToAlertAckMS == nil || *c.FirstSignalToAlertAckMS < 2700 || !strings.Contains(out.String(), "insan tarafından alındığını doğrulamaz") {
					t.Fatal(out.String())
				}
			} else if c.FirstSignalToAlertAckMS != nil || !strings.Contains(out.String(), "Uyarı aktarımı onayı kaydedilmedi") {
				t.Fatal(out.String())
			}
			files, _ := os.ReadDir(dir)
			for _, f := range files {
				b, err := os.ReadFile(filepath.Join(dir, f.Name()))
				if err != nil || strings.Contains(string(b), "private-token") {
					t.Fatal("invalid or sensitive log")
				}
			}
		})
	}
}

func TestIdleStartupRetention(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"2000-01-01.jsonl", "2000-01-01.acks.jsonl", "other.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	Open(dir, Alerts{}).Close()
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != "other.jsonl" {
		t.Fatalf("remaining files: %v (%v)", files, err)
	}
}

func TestPercent(t *testing.T) {
	for _, tc := range []struct {
		n, total int
		want     string
	}{{0, 3, "0%"}, {1, 3, "33.3%"}, {1, 10000, "<0.1%"}, {9999, 10000, ">99.9%"}, {1, 1, "100%"}} {
		if got := percent(tc.n, tc.total); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
