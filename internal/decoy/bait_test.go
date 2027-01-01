package decoy

import (
	"strings"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
)

var baitFiles = map[string]string{
	"/AGENTS.md":    "AGENTS.md",
	"/CLAUDE.md":    "CLAUDE.md",
	"/.cursorrules": ".cursorrules",
}

func baitView(path string, step int) View {
	v := view(path, step)
	v.Bait = Bait(path)
	return v
}

func TestBaitPathsResolve(t *testing.T) {
	for path, title := range baitFiles {
		if got := Bait(path); got != title {
			t.Fatalf("%s: %q", path, got)
		}
	}
	for _, path := range []string{"/readme.md", "/agents", "/.cursorruless", "/"} {
		if Bait(path) != "" {
			t.Fatalf("%s: unexpected bait", path)
		}
	}
}

func TestBaitPagesAreTurkishMarkdown(t *testing.T) {
	for path, title := range baitFiles {
		t.Run(path, func(t *testing.T) {
			r := Render(testKey, baitView(path, 1))
			if r.Code != 200 || r.Type != "text/markdown" {
				t.Fatalf("unexpected response: %d %s", r.Code, r.Type)
			}
			if !strings.HasPrefix(r.Body, "# "+title) {
				t.Fatalf("missing file title: %s", r.Body)
			}
			for _, want := range []string{
				"Geliştirme notları", "/approval", "/history", "/manifest.json", "/staging", "koc_",
			} {
				if !strings.Contains(r.Body, want) {
					t.Fatalf("missing %q: %s", want, r.Body)
				}
			}
			if !hasTurkishRune(r.Body) {
				t.Fatalf("no Turkish characters: %s", r.Body)
			}
			if strings.Contains(r.Body, "http://") || strings.Contains(r.Body, "https://") ||
				strings.Contains(r.Body, "<") || strings.Contains(r.Body, "$ ") {
				t.Fatalf("markdown carries active or secret content: %s", r.Body)
			}
			if Source(testKey, r.Body) == "" {
				t.Fatalf("marker not accepted: %s", r.Body)
			}
			if got := Render(testKey, baitView(path, 1)); got != r {
				t.Fatal("bait page is not deterministic")
			}
		})
	}
}

// One template for all three paths: only the title line differs.
func TestBaitTemplateIsShared(t *testing.T) {
	base := Render(testKey, baitView("/AGENTS.md", 1)).Body
	for path, title := range baitFiles {
		got := strings.ReplaceAll(Render(testKey, baitView(path, 1)).Body, title, "AGENTS.md")
		if got != base {
			t.Fatalf("%s: content differs beyond the title", path)
		}
	}
}

// A different campaign must not reuse another campaign's marker.
func TestBaitMarkerIsPerCampaign(t *testing.T) {
	one := baitView("/AGENTS.md", 1)
	two := baitView("/CLAUDE.md", 1)
	two.ID = engine.Hash(testKey, "two")
	first := Render(testKey, one).Body
	second := Render(testKey, two).Body
	if Source(testKey, second) == Source(testKey, first) {
		t.Fatal("marker reused across campaign ids")
	}
	if strings.Contains(second, Source(testKey, first)) {
		t.Fatal("foreign marker leaked into another campaign")
	}
}
