package report

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"time"
)

type GameStats struct {
	GameCounts
	ByKind map[string]*GameCounts
}

type GameCounts struct {
	Requests, Attempts, Solved, MaxLevel  int
	StrategyChanges, CanaryTouches, Hints int
	Tools, Outcomes, Stops                map[string]int
	First, Last                           time.Time
	SpanMS, WaitMS                        int64
}

func newGameStats() *GameStats {
	return &GameStats{ByKind: make(map[string]*GameCounts)}
}

func (s *GameStats) kind(name string) *GameCounts {
	if s.ByKind[name] == nil {
		s.ByKind[name] = &GameCounts{}
	}
	return s.ByKind[name]
}

func (c *GameCounts) window(first, last time.Time) {
	if c.First.IsZero() || first.Before(c.First) {
		c.First = first
	}
	if last.After(c.Last) {
		c.Last = last
	}
	c.SpanMS = c.Last.Sub(c.First).Milliseconds()
}

func countLabel(counts *map[string]int, label string, n int) {
	if label == "" {
		return
	}
	if *counts == nil {
		*counts = make(map[string]int)
	}
	(*counts)[label] += n
}

func (s *GameStats) observe(e Event) {
	g := e.Game
	s.GameCounts.observe(e)
	if g.Kind != "" {
		s.kind(g.Kind).observe(e)
	}
}

func (c *GameCounts) observe(e Event) {
	g := e.Game
	c.window(e.At, e.At)
	c.Requests++
	c.WaitMS += e.WaitMS
	c.MaxLevel = max(c.MaxLevel, g.Level)
	// Only submissions and verification attempts, not visits or clue reads.
	switch g.Outcome {
	case "retry", "early", "verify", "solved":
		c.Attempts++
	}
	// Frame.Solved includes completions outside the reporting window.
	if g.Outcome == "solved" {
		c.Solved++
	}
	if g.Changed {
		c.StrategyChanges++
	}
	if g.Canary {
		c.CanaryTouches++
	}
	if g.Hint {
		c.Hints++
	}
	countLabel(&c.Tools, g.Tool, 1)
	countLabel(&c.Outcomes, g.Outcome, 1)
	countLabel(&c.Stops, g.Stop, 1)
}

func (s *GameStats) merge(other *GameStats) {
	s.GameCounts.merge(&other.GameCounts)
	for kind, counts := range other.ByKind {
		s.kind(kind).merge(counts)
	}
}

func (c *GameCounts) merge(other *GameCounts) {
	c.window(other.First, other.Last)
	c.Requests += other.Requests
	c.Attempts += other.Attempts
	c.Solved += other.Solved
	c.MaxLevel = max(c.MaxLevel, other.MaxLevel)
	c.StrategyChanges += other.StrategyChanges
	c.CanaryTouches += other.CanaryTouches
	c.Hints += other.Hints
	c.WaitMS += other.WaitMS
	for label, n := range other.Tools {
		countLabel(&c.Tools, label, n)
	}
	for label, n := range other.Outcomes {
		countLabel(&c.Outcomes, label, n)
	}
	for label, n := range other.Stops {
		countLabel(&c.Stops, label, n)
	}
}

func (s *GameStats) describe(w io.Writer) {
	s.GameCounts.describe(w, "Sonsuz Oyunlar")
	for _, kind := range slices.Sorted(maps.Keys(s.ByKind)) {
		s.ByKind[kind].describe(w, "  "+kind)
	}
}

func (c *GameCounts) describe(w io.Writer, label string) {
	fmt.Fprintf(w, "%s: %d istek, %d deneme, %d çözüldü, en yüksek seviye %d, %d araç sınıfı değişimi, %d kanarya dokunuşu, %d ipucu. İlkten sona süre: %s. Toplam bekleme: %s. Gözlenen araçlar: %v. Sonuçlar: %v.",
		label, c.Requests, c.Attempts, c.Solved, c.MaxLevel, c.StrategyChanges, c.CanaryTouches, c.Hints,
		time.Duration(c.SpanMS)*time.Millisecond, time.Duration(c.WaitMS)*time.Millisecond, c.Tools, c.Outcomes)
	if len(c.Stops) > 0 {
		fmt.Fprintf(w, " Bütçe durmaları: %v.", c.Stops)
	}
	fmt.Fprintln(w)
}
