package decoy

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShadowProgression(t *testing.T) {
	for kind, codes := range map[string][3]int{
		"auth": {403, 429, 403}, "reset": {202, 429, 410},
		"checkout": {202, 429, 409}, "api": {202, 429, 409},
		"other": {422, 429, 422},
	} {
		t.Run(kind, func(t *testing.T) {
			v := view("/login", 11)
			v.Mutation, v.Verb, v.Post = kind, "POST", true
			v.ID, v.Fiction = "private-input", "private-note"
			var id string
			traces := map[string]bool{}
			for i, code := range codes {
				v.WriteStep = i + 1
				r := Render(testKey, v)
				var data object
				if r.Code != code || r.Type != "application/json" || json.Unmarshal([]byte(r.Body), &data) != nil ||
					strings.Contains(r.Body, "private-") || r != Render(testKey, v) {
					t.Fatalf("step %d: %+v", v.WriteStep, r)
				}
				op, _ := data["operation_id"].(string)
				trace, _ := data["trace_id"].(string)
				if op == "" || (i > 0 && id != op) || trace == "" || traces[trace] {
					t.Fatalf("unexpected identifiers: %s", r.Body)
				}
				id, traces[trace] = op, true
				if code >= 400 && data["error"] == nil {
					t.Fatal("missing failure reason")
				}
				if code == 202 || code == 429 {
					if delay, _ := data["retry_after"].(float64); delay <= 0 || delay > 60 {
						t.Fatal("invalid retry delay")
					}
				}
			}
			last := Render(testKey, v)
			v.WriteStep = 1000000
			if Render(testKey, v) != last {
				t.Fatal("terminal state changed")
			}
		})
	}
}
