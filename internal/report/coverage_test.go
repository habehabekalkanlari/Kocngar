package report

import (
	"slices"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/intel"
)

func coverageEvent(id, path string, at time.Time, signals ...string) Event {
	e := Event{At: at, Path: path}
	e.ID, e.Signals = id, signals
	return e
}

func TestCoverageEmptyInput(t *testing.T) {
	rules := intel.Rules{
		Paths:     []string{"/.env"},
		Sequences: []intel.Sequence{{Name: "never_seq"}},
	}
	got := ComputeCoverage(rules, nil)
	if got.HasData || len(got.DeadSignatures) != 0 || len(got.TopSignatures) != 0 ||
		len(got.UnmatchedPaths) != 0 || got.DetectionCount != 0 || got.SlowestCampaign != "" {
		t.Fatalf("empty input should yield empty report, got %+v", got)
	}
}

func TestCoverageTable(t *testing.T) {
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	t.Run("dead signature found by path and sequence", func(t *testing.T) {
		rules := intel.Rules{
			Paths: []string{"/.env", "/.git/", "/never"},
			Sequences: []intel.Sequence{
				{Name: "fired_seq"},
				{Name: "dead_seq"},
			},
		}
		events := []Event{
			coverageEvent("c1", "/.env/private", base, "sensitive", "fired_seq"),
			coverageEvent("c1", "/home", base.Add(time.Second)),
		}
		got := ComputeCoverage(rules, events)
		if want := []string{"/.git/", "/never", "dead_seq"}; !slices.Equal(got.DeadSignatures, want) {
			t.Fatalf("DeadSignatures = %v, want %v", got.DeadSignatures, want)
		}
		if len(got.TopSignatures) != 2 || got.TopSignatures[0].Name != "/.env" || got.TopSignatures[0].Count != 1 ||
			got.TopSignatures[1].Name != "fired_seq" || got.TopSignatures[1].Count != 1 {
			t.Fatalf("TopSignatures = %+v", got.TopSignatures)
		}
	})

	t.Run("top signatures sorted by count and capped at ten", func(t *testing.T) {
		var paths []string
		var events []Event
		for i := 1; i <= 12; i++ {
			p := "/p" + string(rune('a'+i-1))
			paths = append(paths, p)
			for range i {
				events = append(events, coverageEvent("c1", p, base))
			}
		}
		got := ComputeCoverage(intel.Rules{Paths: paths}, events)
		if len(got.TopSignatures) != 10 {
			t.Fatalf("TopSignatures length = %d, want 10: %+v", len(got.TopSignatures), got.TopSignatures)
		}
		if got.TopSignatures[0].Name != "/pl" || got.TopSignatures[0].Count != 12 ||
			got.TopSignatures[9].Name != "/pc" || got.TopSignatures[9].Count != 3 {
			t.Fatalf("TopSignatures order = %+v", got.TopSignatures)
		}
		if len(got.DeadSignatures) != 0 {
			t.Fatalf("DeadSignatures = %v", got.DeadSignatures)
		}
	})

	t.Run("unmatched caught paths are normalized and counted", func(t *testing.T) {
		rules := intel.Rules{Paths: []string{"/.env"}}
		events := []Event{
			coverageEvent("c1", "/orders/123", base),
			coverageEvent("c1", "/orders/456", base),
			coverageEvent("c2", "/items/0123456789abcdef01234567", base),
			coverageEvent("c1", "/archive/koc_0123456789abcdef01234567_document_3_89abcdef01234567", base),
			coverageEvent("c1", "/.env/private", base),
			coverageEvent("c1", "/favicon.ico", base),
			coverageEvent("", "/orphan/123", base),
		}
		got := ComputeCoverage(rules, events)
		want := []PathCount{
			{Path: "/orders/{num}", Count: 2},
			{Path: "/archive/{marker}", Count: 1},
			{Path: "/items/{id}", Count: 1},
		}
		if !slices.Equal(got.UnmatchedPaths, want) {
			t.Fatalf("UnmatchedPaths = %+v, want %+v", got.UnmatchedPaths, want)
		}
	})

	t.Run("detection time averages campaigns and finds slowest", func(t *testing.T) {
		events := []Event{
			coverageEvent("slow", "/start", base),
			coverageEvent("slow", "/signal", base.Add(2*time.Second), "sensitive"),
			coverageEvent("fast", "/start", base),
			coverageEvent("fast", "/login", base.Add(time.Second), "auth_failures"),
			coverageEvent("undetected", "/start", base),
			coverageEvent("undetected", "/again", base.Add(5*time.Second)),
		}
		got := ComputeCoverage(intel.Rules{}, events)
		if got.DetectionCount != 2 || got.AverageDetectionMS != 1500 ||
			got.SlowestCampaign != "slow" || got.SlowestDetectionMS != 2000 {
			t.Fatalf("detection = %+v", got)
		}
	})
}

func TestReadAttachesCoverage(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, Alerts{})
	l.SetSignatures(intel.Rules{
		Paths:     []string{"/.env"},
		Sequences: []intel.Sequence{{Name: "quick_seq"}},
	})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id, path string, at time.Time, signals ...string) {
		e := Event{At: at, Path: path}
		e.ID, e.Step, e.State, e.Route, e.Signals = id, 1, "decoy", "other", signals
		l.Add(e)
	}
	add("c1", "/orders/123", base)
	add("c1", "/orders/456", base.Add(time.Second), "sensitive")
	add("c1", "/.env/private", base.Add(2*time.Second), "sensitive", "quick_seq")
	l.Close()

	s, _ := l.Read("")
	c := s.Coverage
	if !c.HasData || len(c.TopSignatures) != 2 || c.TopSignatures[0].Count != 1 {
		t.Fatalf("coverage = %+v", c)
	}
	if len(c.DeadSignatures) != 0 {
		t.Fatalf("dead = %v", c.DeadSignatures)
	}
	if len(c.UnmatchedPaths) != 1 || c.UnmatchedPaths[0] != (PathCount{Path: "/orders/{num}", Count: 2}) {
		t.Fatalf("unmatched = %+v", c.UnmatchedPaths)
	}
	if c.DetectionCount != 1 || c.SlowestCampaign != "c1" || c.SlowestDetectionMS != 1000 || c.AverageDetectionMS != 1000 {
		t.Fatalf("detection = %+v", c)
	}
}
