package report

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/outbound"
	"github.com/saenel/ArtexFight/signatures"
)

type Event struct {
	decoy.View
	At               time.Time
	Method, PathHash string
	Path             string `json:",omitempty"`
	BodyHash         string `json:",omitempty"`
	BodySize         int    `json:",omitempty"`
	Status           int
	WaitMS           int64
	Phase            string
	Agent            string `json:",omitempty"`
	AgentScore       int    `json:",omitempty"`
}
type Alerts struct{ Webhook, Email, Telegram string }
type notification struct {
	resource bool
	Event
	budget bool
}
type Log struct {
	done           chan struct{}
	Dir            string
	Queue          chan Event
	urgent, normal chan notification
	alertMu        sync.Mutex
	summary        atomic.Value // func(string) string
	rules          atomic.Pointer[intel.Rules]
	Dropped        atomic.Uint64
	alerts         Alerts
	workers        sync.WaitGroup
	ackMu          sync.Mutex
	stopAlerts     atomic.Bool
}

func Open(dir string, a Alerts) *Log {
	l := &Log{Dir: dir, Queue: make(chan Event, 8192), urgent: make(chan notification, 128), normal: make(chan notification, 128), alerts: a}
	if rules, err := intel.Load(signatures.Files); err == nil {
		l.rules.Store(&rules)
	}
	l.done = make(chan struct{})
	if a != (Alerts{}) {
		l.workers.Add(2)
		go l.notify(l.urgent)
		go l.notify(l.normal)
	}
	go l.write()
	return l
}

// SetSummary installs a concurrency-safe, cache-only lookup. Pass nil to disable it.
func (l *Log) SetSummary(fn func(id string) string) {
	l.summary.Store(fn)
}

// SetSignatures selects the rule set used for read-only signature suggestions.
func (l *Log) SetSignatures(rules intel.Rules) {
	l.rules.Store(&rules)
}

// BudgetWarning queues a generic notice without creating a campaign or acknowledgment.
func (l *Log) BudgetWarning() {
	l.warning(notification{budget: true})
}
func (l *Log) ResourceWarning() { l.warning(notification{resource: true}) }
func (l *Log) warning(n notification) {
	l.alertMu.Lock()
	defer l.alertMu.Unlock()
	if l.alerts == (Alerts{}) || l.normal == nil {
		return
	}
	select {
	case l.normal <- n:
	default:
		l.Dropped.Add(1)
	}
}

// Close drains disk writes and gives queued alerts five seconds to start.
// In-flight transports finish under their own timeouts.
func (l *Log) Close() {
	close(l.Queue)
	<-l.done
	if l.alerts != (Alerts{}) {
		timer := time.AfterFunc(5*time.Second, func() { l.stopAlerts.Store(true) })
		l.workers.Wait()
		timer.Stop()
	}
}
func (l *Log) Add(e Event) {
	select {
	case l.Queue <- e:
	default:
		l.Dropped.Add(1)
	}
}
func (l *Log) prune(now time.Time) {
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		day := strings.TrimSuffix(strings.TrimSuffix(name, ".jsonl"), ".acks")
		if t, err := time.Parse(time.DateOnly, day); err == nil && now.Sub(t) > 8*24*time.Hour {
			if os.Remove(filepath.Join(l.Dir, name)) != nil {
				log.Print("report retention cleanup failed")
			}
		}
	}
}

type record struct {
	Event
	AlertsConfigured bool `json:",omitempty"`
}

type shadowKey struct{ id, category string }

const shadowCooldown = time.Hour

func (l *Log) write() {
	defer close(l.done)
	defer func() {
		l.alertMu.Lock()
		close(l.normal)
		l.normal = nil
		l.alertMu.Unlock()
	}()
	defer close(l.urgent)
	var file *os.File
	var date string
	nextAlert := make(map[shadowKey]time.Time)
	l.prune(time.Now())
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		var e Event
		select {
		case now := <-ticker.C:
			maps.DeleteFunc(nextAlert, func(_ shadowKey, until time.Time) bool { return !now.Before(until) })
			if file != nil && date < now.UTC().AddDate(0, 0, -7).Format(time.DateOnly) {
				file.Close()
				file = nil
			}
			l.prune(now)
			continue
		case ev, ok := <-l.Queue:
			if !ok {
				if file != nil {
					file.Close()
				}
				return
			}
			e = ev
		}
		if time.Since(e.At) > 7*24*time.Hour {
			continue
		}
		if e.Phase == "" {
			e.Phase = Phase(e.Route, e.Signals)
		} else {
			e.Phase = normalizePhase(e.Phase)
		}
		day := e.At.UTC().Format(time.DateOnly)
		if date != day || file == nil {
			if file != nil {
				file.Close()
			}
			date = day
			var err error
			file, err = os.OpenFile(filepath.Join(l.Dir, day+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				l.Dropped.Add(1)
				continue
			}
		}
		// Only fixed labels may enter shadow metadata.
		switch e.Mutation {
		case "auth", "reset", "checkout", "api", "other":
		default:
			e.Mutation = ""
		}
		switch e.Verb {
		case "POST", "PUT", "DELETE", "PATCH":
		default:
			e.Verb = ""
		}
		configured := l.alerts != (Alerts{})
		alert := configured && (e.Start || e.Source != "")
		key := shadowKey{e.ID, e.Mutation}
		sensitive := configured && e.ID != "" && (e.Mutation == "auth" || e.Mutation == "reset" || e.Mutation == "checkout")
		now := time.Now()
		shadow := sensitive && !now.Before(nextAlert[key])
		alert = alert || shadow
		if json.NewEncoder(file).Encode(record{e, alert}) != nil {
			l.Dropped.Add(1)
		}
		if alert {
			q := l.normal
			if e.Source != "" || shadow {
				q = l.urgent
			}
			select {
			case q <- notification{Event: e}:
				if shadow && len(nextAlert) < 100000 {
					nextAlert[key] = now.Add(shadowCooldown)
				}
			default:
				l.Dropped.Add(1)
			}
		}
	}
}

// Acknowledgments contain no destinations, response bodies or credentials.
type acknowledgment struct {
	ID            string
	At, RequestAt time.Time
	SignalToAckMS int64
}

func (l *Log) acknowledge(e Event) {
	now := time.Now().UTC()
	ack := acknowledgment{e.ID, now, e.At, e.SignalAgeMS + now.Sub(e.At).Milliseconds()}
	l.ackMu.Lock()
	defer l.ackMu.Unlock()
	f, err := os.OpenFile(filepath.Join(l.Dir, e.At.UTC().Format(time.DateOnly)+".acks.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		err = json.NewEncoder(f).Encode(ack)
		f.Close()
	}
	if err != nil {
		l.Dropped.Add(1)
	}
}

func (n notification) payload() []byte {
	if n.resource {
		return []byte(`{"message":"Depolama veya kapasite düşük. Koçngar günlüklerini ve panosunu kontrol edin."}`)
	}
	if n.budget {
		return []byte(`{"message":"LLM bütçesi %80'e ulaştı."}`)
	}
	data, _ := json.Marshal(struct {
		ID, State, Source    string
		Score                int
		Signals, FirstRoutes []string
		SignalToQueueMS      int64
		Mutation, Verb       string `json:",omitempty"`
	}{n.ID, n.State, n.Source, n.Score, n.Signals, n.FirstRoutes, n.SignalAgeMS + time.Since(n.At).Milliseconds(), n.Mutation, n.Verb})
	return data
}

func (l *Log) notify(q chan notification) {
	defer l.workers.Done()
	client := http.Client{Transport: outbound.Transport(true), Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	post := func(url string, data []byte) bool {
		res, err := client.Post(url, "application/json", bytes.NewReader(data))
		if err != nil {
			log.Print("alert transport failed")
			return false
		}
		res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			log.Print("alert rejected")
			return false
		}
		return true
	}
	for n := range q {
		if l.stopAlerts.Load() {
			l.Dropped.Add(uint64(1 + len(q)))
			return
		}
		data := n.payload()
		a := l.alerts
		needsAck := !n.budget && !n.resource
		if a.Webhook != "" && post(a.Webhook, data) && needsAck {
			l.acknowledge(n.Event)
			needsAck = false
		}
		if a.Telegram != "" {
			b, _ := json.Marshal(map[string]string{"chat_id": a.Telegram, "text": string(data)})
			if post("https://api.telegram.org/bot"+os.Getenv("TELEGRAM_BOT_TOKEN")+"/sendMessage", b) && needsAck {
				l.acknowledge(n.Event)
				needsAck = false
			}
		}
		if a.Email != "" {
			if mail(a.Email, data) != nil {
				log.Print("mail relay failed")
			} else if needsAck {
				l.acknowledge(n.Event)
			}
		}
	}
}

func mail(to string, data []byte) error {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:25", 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, "localhost")
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.Mail("alerts@localhost"); err != nil {
		return err
	}
	if err = c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "Subject: Koçngar olayı\r\n\r\n%s\r\n", data); err != nil {
		return err
	}
	return w.Close()
}

type Totals struct {
	Phase                                                string
	Agent                                                string           `json:",omitempty"`
	AgentScore                                           int              `json:",omitempty"`
	SignatureDrafts                                      []SignatureDraft `json:",omitempty"`
	Games                                                *GameStats       `json:",omitempty"`
	Evidence                                             []string         `json:",omitempty"`
	Cluster                                              string           `json:",omitempty"`
	ShadowWrites                                         int
	ShadowCategories                                     map[string]int `json:",omitempty"`
	AISummary                                            string         `json:",omitempty"`
	Delayed                                              int
	FirstSignalToDiversionMS                             int64
	Requests, Diverted, Origin, Canaries, AfterDetection int
	WaitMS                                               int64
	Score                                                int
	Last                                                 time.Time
	AlertsConfigured                                     bool
	FirstSignalToAlertAckMS                              *int64 `json:",omitempty"`
	Cost                                                 Cost
}

type timing struct {
	firstDiversion, start, ack time.Time
}

func scanFile(path string, visit func([]byte)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		visit(scan.Bytes())
	}
	if scan.Err() != nil {
		log.Print("timeline read incomplete")
	}
}

type Summary struct {
	Campaigns map[string]*Totals
	Signals   map[string]int
	WaitMS    int64
	Dropped   uint64
	Coverage  CoverageReport
}

func (l *Log) Read(id string) (Summary, []Event) {
	s := Summary{Campaigns: map[string]*Totals{}, Signals: map[string]int{}, Dropped: l.Dropped.Load()}
	events := []Event{}
	now := time.Now().UTC()
	cutoff := now.Add(-7 * 24 * time.Hour)
	times := make(map[string]*timing)
	rules := l.rules.Load()
	suggestEvents := make(map[string][]Event)
	costEvents := make(map[string][]Event)
	var coverageEvents []Event
	for i := 7; i >= 0; i-- {
		base := filepath.Join(l.Dir, now.AddDate(0, 0, -i).Format(time.DateOnly))
		// Files are ordered by decision day, but lines are in completion order.
		// Only this day's unresolved origin decisions need buffering.
		pending := make(map[string][]int64)
		scanFile(base+".jsonl", func(line []byte) {
			var e record
			if json.Unmarshal(line, &e) != nil || e.At.Before(cutoff) || e.At.After(now) || id != "" && e.ID != id {
				return
			}
			e.Phase = normalizePhase(e.Phase)
			if id != "" {
				events = append(events, e.Event)
			}
			slim := Event{At: e.At, Path: e.Path, Phase: e.Phase}
			slim.ID, slim.Signals = e.ID, e.Signals
			coverageEvents = append(coverageEvents, slim)
			if rules != nil && e.ID != "" && e.Path != "" {
				suggestEvents[e.ID] = append(suggestEvents[e.ID], slim)
			}
			for _, sig := range e.Signals {
				s.Signals[sig]++
			}
			if e.ID == "" {
				return
			}
			// Every recorded event feeds the estimate, diverted or not.
			costEvents[e.ID] = append(costEvents[e.ID], Event{At: e.At, BodySize: e.BodySize})
			t := s.Campaigns[e.ID]
			if t == nil {
				t = &Totals{}
				s.Campaigns[e.ID] = t
				times[e.ID] = &timing{}
			}
			when := times[e.ID]
			t.AlertsConfigured = t.AlertsConfigured || e.AlertsConfigured
			if phaseRank(e.Phase) > phaseRank(t.Phase) {
				t.Phase = e.Phase
			}
			if e.Agent != "" && e.AgentScore > t.AgentScore {
				t.Agent, t.AgentScore = e.Agent, e.AgentScore
			}
			t.Requests++
			if e.Game != nil {
				if t.Games == nil {
					t.Games = newGameStats()
				}
				t.Games.observe(e.Event)
			}
			if e.Mutation != "" {
				t.ShadowWrites++
				if t.ShadowCategories == nil {
					t.ShadowCategories = make(map[string]int)
				}
				t.ShadowCategories[e.Mutation]++
			}
			if e.Start && (when.start.IsZero() || e.At.Before(when.start)) {
				when.start = e.At
				t.FirstSignalToDiversionMS = e.SignalAgeMS
			}
			if e.Cluster != "" && t.Cluster == "" {
				t.Cluster = e.Cluster
			}
			if e.Score >= t.Score && len(e.Evidence) > 0 {
				t.Evidence = e.Evidence
			}
			t.Score = max(t.Score, e.Score)
			if e.At.After(t.Last) {
				t.Last = e.At
			}
			if e.Step > 0 {
				if when.firstDiversion.IsZero() || e.At.Before(when.firstDiversion) {
					when.firstDiversion = e.At
				}
				t.Diverted++
				if e.WaitMS > 0 {
					t.Delayed++
				}
				t.WaitMS += e.WaitMS
				s.WaitMS += e.WaitMS
			} else if e.State == "observe" {
				t.Origin++
				// Responses finish out of order. An earlier diversion may still arrive.
				if !when.firstDiversion.IsZero() && e.At.After(when.firstDiversion) {
					t.AfterDetection++
				} else {
					pending[e.ID] = append(pending[e.ID], e.At.UnixNano())
				}
			}
			if e.Source != "" {
				t.Canaries++
			}
		})
		for key, origins := range pending {
			first := times[key].firstDiversion
			if first.IsZero() {
				continue
			}
			for _, at := range origins {
				if at > first.UnixNano() {
					s.Campaigns[key].AfterDetection++
				}
			}
		}
		scanFile(base+".acks.jsonl", func(line []byte) {
			var a acknowledgment
			if json.Unmarshal(line, &a) != nil || a.RequestAt.Before(cutoff) || a.At.Before(a.RequestAt) || a.At.After(now) || a.SignalToAckMS < 0 {
				return
			}
			if when := times[a.ID]; when != nil && (when.ack.IsZero() || a.At.Before(when.ack)) {
				when.ack = a.At
				t := s.Campaigns[a.ID]
				t.AlertsConfigured = true
				t.FirstSignalToAlertAckMS = &a.SignalToAckMS
			}
		})
	}
	for k, t := range s.Campaigns {
		t.Cost = EstimateCost(costEvents[k])
		if t.Diverted == 0 && t.Canaries == 0 && t.ShadowWrites == 0 && t.Games == nil && t.AgentScore < 50 {
			delete(s.Campaigns, k)
		}
	}
	if rules != nil {
		for cid, t := range s.Campaigns {
			if campaignEvents := suggestEvents[cid]; len(campaignEvents) > 0 {
				t.SignatureDrafts = SuggestSignatures(campaignEvents, *rules)
			}
		}
	}
	var coverageRules intel.Rules
	if rules != nil {
		coverageRules = *rules
	}
	s.Coverage = ComputeCoverage(coverageRules, coverageEvents)
	if t := s.Campaigns[id]; id != "" && t != nil {
		if lookup, _ := l.summary.Load().(func(string) string); lookup != nil {
			t.AISummary = strings.TrimSpace(lookup(id))
		}
	}
	slices.SortStableFunc(events, func(a, b Event) int { return a.At.Compare(b.At) })
	return s, events
}

type Overview struct {
	Games                                                *GameStats `json:",omitempty"`
	ShadowWrites                                         int
	ShadowCategories                                     map[string]int `json:",omitempty"`
	Requests, Diverted, Origin, Canaries, AfterDetection int
	WaitMS                                               int64
	Cost                                                 Cost
}

func (s Summary) Overview() Overview {
	all := Overview{ShadowCategories: make(map[string]int)}
	for _, t := range s.Campaigns {
		if t.Games != nil {
			if all.Games == nil {
				all.Games = newGameStats()
			}
			all.Games.merge(t.Games)
		}
		all.ShadowWrites += t.ShadowWrites
		for category, count := range t.ShadowCategories {
			all.ShadowCategories[category] += count
		}
		all.Requests += t.Requests
		all.Diverted += t.Diverted
		all.Origin += t.Origin
		all.AfterDetection += t.AfterDetection
		all.Canaries += t.Canaries
		all.WaitMS += t.WaitMS
		all.Cost = all.Cost.add(t.Cost)
	}
	return all
}

func percent(n, total int) string {
	if total == 0 {
		return "—"
	}
	p := 100 * float64(n) / float64(total)
	if n > 0 && p < 0.1 {
		return "<0.1%"
	}
	if n < total && p > 99.9 {
		return ">99.9%"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", p), ".0") + "%"
}

func describeTotals(w io.Writer, t Overview) {
	if t.Requests == 0 {
		fmt.Fprintln(w, "Saptırma veya kanarya isabeti olan kampanya kaydedilmedi.")
		return
	}
	fmt.Fprintf(w, "%d / %d gözlemlenen istek saptırıldı (%s). Gerçek siteye gönderilen: %d (tespitten sonra %d). Kanarya isabeti: %d. Toplam bekleme: %s.\n", t.Diverted, t.Requests, percent(t.Diverted, t.Requests), t.Origin, t.AfterDetection, t.Canaries, time.Duration(t.WaitMS)*time.Millisecond)
	fmt.Fprintf(w, "Gölge yazma: %d", t.ShadowWrites)
	for _, category := range slices.Sorted(maps.Keys(t.ShadowCategories)) {
		fmt.Fprintf(w, " %s (%d)", category, t.ShadowCategories[category])
	}
	fmt.Fprintln(w)
	if t.Cost.Interactions > 0 {
		fmt.Fprintf(w, "Tahmini maliyet: $%.4f · tahmini token %d (girdi %d, çıktı %d) · etkileşim %d · süre %s. Varsayım: girdi $%.2f/M, çıktı $%.2f/M token. Gerçek fatura değil.\n",
			t.Cost.USD, t.Cost.Tokens, t.Cost.InputTokens, t.Cost.OutputTokens, t.Cost.Interactions, time.Duration(t.Cost.SpanMS)*time.Millisecond, InputUSDPerMTok, OutputUSDPerMTok)
	}
	if t.Games != nil {
		t.Games.describe(w)
	}
}

func Describe(w io.Writer, s Summary, events []Event) {
	fmt.Fprintf(w, "Koçngar | son 7 gün | Kampanyalar: %d\n", len(s.Campaigns))
	describeTotals(w, s.Overview())
	fmt.Fprintf(w, "Bekleme istekler boyunca toplanır (%.4g istek-saati). Tespit, gözlemlenen ilk saptırmadır. Gerçek site, başarılı yanıtları değil yönlendirme kararlarını sayar.\nBaşlangıçtan beri düşürülen kayıt veya uyarı: %d\n", float64(s.WaitMS)/3600000, s.Dropped)
	names := make([]string, 0, len(s.Signals))
	for name := range s.Signals {
		names = append(names, name)
	}
	slices.Sort(names)
	slices.SortStableFunc(names, func(a, b string) int { return s.Signals[b] - s.Signals[a] })
	if len(names) > 0 {
		fmt.Fprint(w, "En sık sinyaller:")
		for _, name := range names[:min(5, len(names))] {
			fmt.Fprintf(w, " %s (%d)", name, s.Signals[name])
		}
		fmt.Fprintln(w)
	}
	ids := make([]string, 0, len(s.Campaigns))
	for id := range s.Campaigns {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		t := s.Campaigns[id]
		if t.AISummary != "" {
			fmt.Fprintf(w, "\nKesin deterministik metrikler | Geciktirilen istek: %d", t.Delayed)
		}
		fmt.Fprintf(w, "\nKampanya %s: ", id)
		describeTotals(w, Overview{
			Requests: t.Requests, Diverted: t.Diverted, Origin: t.Origin, Canaries: t.Canaries,
			AfterDetection: t.AfterDetection, WaitMS: t.WaitMS, Cost: t.Cost,
			ShadowWrites: t.ShadowWrites, ShadowCategories: t.ShadowCategories, Games: t.Games,
		})
		fmt.Fprintf(w, "Faz: %s\n", normalizePhase(t.Phase))
		if t.Agent != "" && t.AgentScore >= 50 {
			fmt.Fprintf(w, "Muhtemel ajan: %s (%%%d)\n", t.Agent, t.AgentScore)
		}
		if len(t.SignatureDrafts) > 0 {
			fmt.Fprintln(w, "İmza önerileri:")
			for _, draft := range t.SignatureDrafts {
				fmt.Fprintln(w, draft.YAML)
			}
		}
		if ms := t.FirstSignalToAlertAckMS; ms != nil {
			fmt.Fprintf(w, "İlk sinyalden uyarı aktarımı onayına: %s. Bu, insan tarafından alındığını doğrulamaz.\n", time.Duration(*ms)*time.Millisecond)
		} else if t.AlertsConfigured {
			fmt.Fprintln(w, "Uyarı aktarımı onayı kaydedilmedi.")
		}
		if t.AISummary != "" {
			fmt.Fprintf(w, "\nGüvenilmeyen yapay zeka danışmanlığı: %q\n\n", t.AISummary)
		}
	}
	for _, e := range events {
		fmt.Fprintf(w, "%s %s %s %d %s score=%d prior=%d signals=%v source=%s", e.At.Format(time.RFC3339), e.Method, e.Route, e.Status, e.State, e.Score, e.Carry, e.Signals, e.Source)
		if e.Cluster != "" {
			fmt.Fprintf(w, " pattern=%s", e.Cluster)
		}
		if e.Mutation != "" {
			fmt.Fprintf(w, " mutation=%s verb=%s write_step=%d", e.Mutation, e.Verb, e.WriteStep)
		}
		if g := e.Game; g != nil {
			fmt.Fprintf(w, " game=%s level=%d theme=%s action=%s tool=%s outcome=%s solved_total=%d progress=%d hint=%t changed=%t canary=%t stop=%s wait_ms=%d",
				g.Kind, g.Level, g.Theme, g.Action, g.Tool, g.Outcome, g.Solved, g.Progress, g.Hint, g.Changed, g.Canary, g.Stop, e.WaitMS)
		}
		fmt.Fprintln(w)
	}
}
