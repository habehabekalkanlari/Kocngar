package games

import (
	"strings"
	"testing"
	"time"
)

func TestCampaignLimits(t *testing.T) {
	const seed = "000102030405060708090a0b"
	for _, reason := range []string{"bytes", "responses", "levels", "time", "stall", "disabled hints", "fast", "early"} {
		t.Run(reason, func(t *testing.T) {
			c := Defaults()
			now := time.Unix(12345, 0)
			s := State{}
			var f Frame
			visit := func(path, answer string) string {
				return s.Play(c, now, Input{Path: path, Answer: answer, Route: "admin"}, func(int) string { return seed }, func(frame *Frame) string {
					f = *frame
					return Render(f, seed, "synthetic")
				})
			}
			if reason == "early" {
				s.Solved = 5
			}
			if reason == "responses" {
				c.MaxResponses = 1
			}
			visit("/vault", "")
			switch reason {
			case "stall", "disabled hints":
				c.Hints = reason == "stall"
				now = now.Add(time.Minute)
				body := visit("/vault", "")
				if f.Outcome != "stalled" || strings.Contains(body, "ticket_hint") != c.Hints {
					t.Fatal(f)
				}
				return
			case "early":
				now = now.Add(time.Minute)
				visit("/vault/6/clue", "")
				answer := Puzzle(seed, "admin", 6).Answer
				visit("/vault/6/submit", answer)
				if f.Outcome != "early" {
					t.Fatal(f)
				}
				now = now.Add(2 * time.Second)
				visit("/vault/6/submit", answer)
				if f.Outcome != "solved" {
					t.Fatal(f)
				}
				return
			case "time":
				now = now.Add(240 * time.Minute)
			case "levels", "fast", "bytes":
				if reason == "levels" {
					c.MaxLevels = 1
				}
				visit("/vault/1/clue", "")
				if reason == "bytes" {
					c.MaxBytes = s.Bytes + 1
				}
				visit("/vault/1/submit", Puzzle(seed, "admin", 1).Answer)
				if reason == "bytes" && s.Solved != 0 {
					t.Fatal("over-budget solve committed")
				}
				if reason == "fast" {
					if !strings.Contains(visit("/vault/2/clue", ""), "verify_url") {
						t.Fatal(f)
					}
					visit("/vault/2/submit", Puzzle(seed, "admin", 2).Answer)
					if s.Solved != 1 || f.Outcome != "verify" {
						t.Fatal(f)
					}
					return
				}
			}
			before := s.Bytes
			for range 3 {
				if visit("/vault", "") != Maintenance || s.Bytes != before || s.Stop != reason {
					t.Fatal(s)
				}
			}
		})
	}
}
