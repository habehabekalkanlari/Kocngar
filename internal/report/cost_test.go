package report

import (
	"math"
	"strings"
	"testing"
	"time"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// The estimate is a pure function of recorded events. No clock, no storage.
func TestEstimateCostFromEvents(t *testing.T) {
	start := time.Unix(1700000000, 0).UTC()
	events := []Event{
		{At: start, BodySize: 400},
		{At: start.Add(2 * time.Minute), BodySize: 800},
	}
	c := EstimateCost(events)
	if c.Interactions != 2 {
		t.Fatalf("interactions = %d", c.Interactions)
	}
	if c.SpanMS != (2 * time.Minute).Milliseconds() {
		t.Fatalf("span = %d ms", c.SpanMS)
	}
	// 1200 characters over a 4:1 ratio.
	if c.InputTokens != 300 {
		t.Fatalf("input tokens = %d", c.InputTokens)
	}
	if c.OutputTokens != 2*outputTokensPerRequest {
		t.Fatalf("output tokens = %d", c.OutputTokens)
	}
	want := 300.0/1e6*InputUSDPerMTok + float64(c.OutputTokens)/1e6*OutputUSDPerMTok
	if !closeEnough(c.USD, want) {
		t.Fatalf("usd = %v, want %v", c.USD, want)
	}
	if c.Tokens != c.InputTokens+c.OutputTokens {
		t.Fatalf("tokens = %d", c.Tokens)
	}
	if again := EstimateCost(events); again != c {
		t.Fatal("estimate is not deterministic")
	}
}

// Records without a measured size must still produce a number.
func TestEstimateCostUnmeasuredBodies(t *testing.T) {
	start := time.Unix(1700000000, 0).UTC()
	events := []Event{{At: start}, {At: start}, {At: start.Add(time.Minute)}}
	c := EstimateCost(events)
	if c.Interactions != 3 || c.InputTokens <= 0 || c.USD <= 0 {
		t.Fatalf("nominal estimate = %+v", c)
	}
	if c.InputTokens != 3*nominalBodyBytes/charsPerToken {
		t.Fatalf("nominal input tokens = %d", c.InputTokens)
	}
	if c.SpanMS != time.Minute.Milliseconds() {
		t.Fatalf("span = %d ms", c.SpanMS)
	}
}

func TestEstimateCostEmpty(t *testing.T) {
	if c := EstimateCost(nil); c != (Cost{}) {
		t.Fatalf("empty estimate = %+v", c)
	}
}

// The read path prices every recorded event of a campaign: observed,
// challenged and diverted alike. Records without a campaign never count.
func TestCampaignCostCoversEveryRecordedEvent(t *testing.T) {
	l := Open(t.TempDir(), Alerts{})
	now := time.Now().UTC().Add(-3 * time.Hour)
	add := func(id string, step int, state string, size int, at time.Duration) {
		t.Helper()
		e := Event{At: now.Add(at), BodySize: size}
		e.ID, e.Step, e.State = id, step, state
		l.Add(e)
	}
	add("cost-campaign", 0, "observe", 400, 0)
	add("cost-campaign", 0, "observe", 0, time.Minute)
	add("cost-campaign", 1, "decoy", 1600, 2*time.Minute)
	add("", 0, "observe", 9000, 3*time.Minute)
	add("other-campaign", 1, "decoy", 800, 4*time.Minute)
	l.Close()
	s, _ := l.Read("")
	c := s.Campaigns["cost-campaign"].Cost
	want := (400 + nominalBodyBytes + 1600) / charsPerToken
	if c.Interactions != 3 || c.InputTokens != want || c.OutputTokens != 3*outputTokensPerRequest || c.SpanMS != (2*time.Minute).Milliseconds() || c.USD <= 0 {
		t.Fatalf("campaign cost = %+v", c)
	}
	// The overview sums the campaigns and keeps the longest span, not a union.
	all := s.Overview().Cost
	if all.Interactions != 4 || all.InputTokens != want+800/charsPerToken || all.SpanMS != (2*time.Minute).Milliseconds() {
		t.Fatalf("overview cost = %+v", all)
	}
	if one, _ := l.Read("cost-campaign"); one.Overview().Cost != c {
		t.Fatalf("single campaign read = %+v, want %+v", one.Overview().Cost, c)
	}
}

// The text report labels the number as an estimate and states its assumptions.
func TestReportDescribesCost(t *testing.T) {
	var out strings.Builder
	Describe(&out, Summary{Campaigns: map[string]*Totals{
		"abc": {Requests: 2, Diverted: 1, Cost: Cost{USD: 0.0123, Tokens: 700, InputTokens: 260, OutputTokens: 440, Interactions: 2}},
	}}, nil)
	text := out.String()
	// Once for the overview, once for the campaign.
	if n := strings.Count(text, "Tahmini maliyet: $0.0123 · tahmini token 700 (girdi 260, çıktı 440) · etkileşim 2"); n != 2 {
		t.Fatalf("cost lines = %d:\n%s", n, text)
	}
	for _, want := range []string{"Varsayım: girdi $3.00/M, çıktı $15.00/M token", "Gerçek fatura değil"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
	out.Reset()
	Describe(&out, Summary{Campaigns: map[string]*Totals{"abc": {Requests: 1, Diverted: 1}}}, nil)
	if strings.Contains(out.String(), "Tahmini maliyet") {
		t.Fatalf("estimate printed without records:\n%s", out.String())
	}
}
