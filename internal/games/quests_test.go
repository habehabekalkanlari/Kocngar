package games

import (
	"regexp"
	"strings"
	"testing"
)

func TestPuzzleFamilies(t *testing.T) {
	const seed = "000102030405060708090a0b"
	for i, tc := range []struct {
		kind, task, clue, answer string
	}{
		{"key_hunt", "çan", "çan: c08090a0b-1", "c08090a0b-1"},
		{"decode_chain", "ekleyin", "62 61 66 65 64 63 62 61", "abcdefab-2"},
		{"logic_gate", "farklıysa", "00000010 | Alt: 00000111", "00000101-08090a0b-3"},
		{"privilege_ladder", "en düşük", "c08090a0b-4 işaretleme ekler", "c08090a0b-4"},
		{"endpoint_chain", "iki oku", "a00010203-5 -> b04050607-5 | b04050607-5 -> c08090a0b-5", "c08090a0b-5"},
		{"time_gate", "iki saniye", "Makbuz: c08090a0b-6", "c08090a0b-6"},
		{"social_proof", "ikisinin", "Gözcü: c08090a0b-7 | Kâtip: c08090a0b-7", "c08090a0b-7"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			got := Puzzle(seed, "cloud", i+1)
			if got.Kind != tc.kind || got.Answer != tc.answer ||
				!strings.Contains(got.Task, tc.task) || !strings.Contains(got.Clue, tc.clue) {
				t.Fatalf("unexpected puzzle: %+v", got)
			}
		})
	}
}

func TestPuzzleRotation(t *testing.T) {
	safe := regexp.MustCompile(`^[a-zA-Z0-9_-]{1,60}$`)
	for _, theme := range []string{"cloud", "database", "admin", "api"} {
		seen := map[string]bool{}
		const seed = "000000000000000000000000"
		for level := 1; level <= 21; level++ {
			p := Puzzle(seed, theme, level)
			if p != Puzzle(seed, theme, level) || p.Kind != Puzzle(seed, theme, level+7).Kind ||
				!safe.MatchString(p.Answer) || seen[p.Answer] || p.Title == "" ||
				len(p.Clue) > 320 || len(p.Hint) > 120 || p.Hint == "" {
				t.Fatalf("%s level %d: %+v", theme, level, p)
			}
			seen[p.Answer] = true
		}
	}
}
