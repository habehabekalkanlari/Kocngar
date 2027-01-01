package report

import (
	"slices"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
)

// SignatureCount reports how often one configured signature fired.
type SignatureCount struct {
	Name  string
	Count int
}

// PathCount reports how often a normalized unmatched path entered campaigns.
type PathCount struct {
	Path  string
	Count int
}

// CoverageReport summarizes signature usefulness and coverage gaps.
// It is computed only from the supplied rules and events.
type CoverageReport struct {
	HasData            bool
	DeadSignatures     []string
	TopSignatures      []SignatureCount
	UnmatchedPaths     []PathCount
	DetectionCount     int
	AverageDetectionMS float64
	SlowestCampaign    string
	SlowestDetectionMS int64
}

type coverageSignature struct {
	name     string
	prefix   string
	sequence bool
}

// ComputeCoverage is pure: equal inputs always produce the same report.
// An empty event list yields an empty report, even when rules are present.
func ComputeCoverage(rules intel.Rules, events []Event) CoverageReport {
	if len(events) == 0 {
		return CoverageReport{}
	}
	report := CoverageReport{HasData: true}

	seen := map[string]bool{}
	var signatures []coverageSignature
	for _, prefix := range rules.Paths {
		if prefix == "" || seen[prefix] {
			continue
		}
		seen[prefix] = true
		signatures = append(signatures, coverageSignature{name: prefix, prefix: prefix})
	}
	for _, sequence := range rules.Sequences {
		if sequence.Name == "" || seen[sequence.Name] {
			continue
		}
		seen[sequence.Name] = true
		signatures = append(signatures, coverageSignature{name: sequence.Name, sequence: true})
	}

	counts := make([]int, len(signatures))
	for _, e := range events {
		path := cleanPath(e.Path)
		for i := range signatures {
			sig := signatures[i]
			if sig.sequence {
				if slices.Contains(e.Signals, sig.name) {
					counts[i]++
				}
				continue
			}
			if path != "" && engine.PathMatches(path, sig.prefix) {
				counts[i]++
			}
		}
	}
	for i, sig := range signatures {
		if counts[i] == 0 {
			report.DeadSignatures = append(report.DeadSignatures, sig.name)
		} else {
			report.TopSignatures = append(report.TopSignatures, SignatureCount{Name: sig.name, Count: counts[i]})
		}
	}
	slices.Sort(report.DeadSignatures)
	slices.SortFunc(report.TopSignatures, func(a, b SignatureCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	if len(report.TopSignatures) > 10 {
		report.TopSignatures = report.TopSignatures[:10]
	}

	unmatched := map[string]int{}
	for _, e := range events {
		if e.ID == "" {
			continue
		}
		raw := cleanPath(e.Path)
		if raw == "" || matchesSignaturePath(raw, rules.Paths) || isNoisePath(raw) {
			continue
		}
		pattern := NormalizePathPattern(raw)
		if pattern == "" {
			continue
		}
		unmatched[pattern]++
	}
	for pattern, count := range unmatched {
		report.UnmatchedPaths = append(report.UnmatchedPaths, PathCount{Path: pattern, Count: count})
	}
	slices.SortFunc(report.UnmatchedPaths, func(a, b PathCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		switch {
		case a.Path < b.Path:
			return -1
		case a.Path > b.Path:
			return 1
		}
		return 0
	})

	type span struct{ first, firstSignal time.Time }
	spans := map[string]*span{}
	for _, e := range events {
		if e.ID == "" {
			continue
		}
		s := spans[e.ID]
		if s == nil {
			s = &span{}
			spans[e.ID] = s
		}
		if s.first.IsZero() || e.At.Before(s.first) {
			s.first = e.At
		}
		if len(e.Signals) > 0 && (s.firstSignal.IsZero() || e.At.Before(s.firstSignal)) {
			s.firstSignal = e.At
		}
	}
	var total, slowest time.Duration
	for id, s := range spans {
		if s.firstSignal.IsZero() {
			continue
		}
		d := s.firstSignal.Sub(s.first)
		if d < 0 {
			d = 0
		}
		report.DetectionCount++
		total += d
		if slowest == 0 && report.SlowestCampaign == "" || d > slowest || d == slowest && id < report.SlowestCampaign {
			slowest = d
			report.SlowestCampaign = id
		}
	}
	if report.DetectionCount > 0 {
		report.AverageDetectionMS = float64(total/time.Microsecond) / 1000 / float64(report.DetectionCount)
		report.SlowestDetectionMS = slowest.Milliseconds()
	}
	return report
}
