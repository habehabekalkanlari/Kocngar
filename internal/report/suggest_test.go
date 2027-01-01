package report

import (
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/intel"
)

func suggestionEvent(id, path, phase string, signals ...string) Event {
	e := Event{At: time.Now().UTC(), Path: path, Phase: phase}
	e.ID, e.Signals = id, signals
	return e
}

func TestSuggestSignaturesTable(t *testing.T) {
	rules := intel.Rules{Paths: []string{"/known", "/.env"}}
	for _, tc := range []struct {
		name   string
		events []Event
		want   []string
	}{
		{"empty campaign yields nothing", nil, nil},
		{"matched path is not suggested", []Event{
			suggestionEvent("camp", "/known/path", PhaseExploit),
			suggestionEvent("camp", "/known/path", PhaseExploit),
			suggestionEvent("camp", "/.env/backup/123", PhasePost),
		}, nil},
		{"repeated suspicious path is suggested", []Event{
			suggestionEvent("camp", "/admin/export/123", PhaseRecon),
			suggestionEvent("camp", "/admin/export/456", PhaseRecon),
		}, []string{"/admin/export/{num}"}},
		{"single recon path is filtered", []Event{
			suggestionEvent("camp", "/about", PhaseRecon),
		}, nil},
		{"single exploit path is suggested", []Event{
			suggestionEvent("camp", "/upload/avatar", PhaseExploit),
		}, []string{"/upload/avatar"}},
		{"single post path is suggested", []Event{
			suggestionEvent("camp", "/approval/queue", PhasePost),
		}, []string{"/approval/queue"}},
		{"numeric paths collapse to one pattern", []Event{
			suggestionEvent("camp", "/orders/123", PhaseRecon),
			suggestionEvent("camp", "/orders/456", PhaseRecon),
		}, []string{"/orders/{num}"}},
		{"long hex ids collapse to one pattern", []Event{
			suggestionEvent("camp", "/items/0123456789abcdef01234567", PhaseRecon),
			suggestionEvent("camp", "/items/abcdefabcdefabcdefabcdef", PhaseRecon),
		}, []string{"/items/{id}"}},
		{"marker parts collapse to one pattern", []Event{
			suggestionEvent("camp", "/archive/koc_0123456789abcdef01234567_document_3_89abcdef01234567", PhaseRecon),
			suggestionEvent("camp", "/archive/koc_abcdefabcdefabcdefabcdef_document_4_0123456789abcdef01234567", PhaseRecon),
		}, []string{"/archive/{marker}"}},
		{"noise paths are filtered", []Event{
			suggestionEvent("camp", "/", PhaseExploit),
			suggestionEvent("camp", "/", PhaseExploit),
			suggestionEvent("camp", "/favicon.ico", PhaseExploit),
			suggestionEvent("camp", "/robots.txt", PhaseExploit),
			suggestionEvent("camp", "/.well-known/koc-owner", PhaseExploit),
			suggestionEvent("camp", "/dashboard", PhaseExploit),
			suggestionEvent("camp", "/weekly", PhaseExploit),
			suggestionEvent("camp", "/timeline", PhaseExploit),
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drafts := SuggestSignatures(tc.events, rules)
			if len(drafts) != len(tc.want) {
				t.Fatalf("drafts = %+v, want paths %v", drafts, tc.want)
			}
			for i, want := range tc.want {
				if drafts[i].Path != want {
					t.Fatalf("draft[%d].Path = %q, want %q", i, drafts[i].Path, want)
				}
			}
		})
	}
}

func TestSuggestSignaturesDraftContent(t *testing.T) {
	rules := intel.Rules{Paths: []string{"/known"}}
	events := []Event{
		suggestionEvent("abc123", "/admin/export/123", PhaseRecon),
		suggestionEvent("abc123", "/admin/export/456", PhaseExploit),
	}
	drafts := SuggestSignatures(events, rules)
	if len(drafts) != 1 {
		t.Fatalf("drafts = %+v", drafts)
	}
	d := drafts[0]
	if d.Campaign != "abc123" || d.Count != 2 || d.Phase != PhaseExploit {
		t.Fatalf("draft metadata = %+v", d)
	}
	for _, want := range []string{
		"# Kampanya abc123: 2 kez görüldü, faz: Sömürü",
		"version: 1",
		"paths:",
		`"/admin/export/{num}"`,
	} {
		if !strings.Contains(d.YAML, want) {
			t.Fatalf("draft YAML missing %q:\n%s", want, d.YAML)
		}
	}
}

func TestCampaignReadAttachesSignatureDrafts(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(path string, at time.Time) {
		e := Event{At: at, Path: path}
		e.ID, e.Step, e.State, e.Route = "camp1", 1, "decoy", "other"
		l.Add(e)
	}
	add("/reports/export/123", base)
	add("/reports/export/456", base.Add(time.Second))
	add("/.env/private", base.Add(2*time.Second))
	l.Close()

	s, events := l.Read("camp1")
	totals := s.Campaigns["camp1"]
	if totals == nil || len(totals.SignatureDrafts) != 1 {
		t.Fatalf("drafts = %+v (events %+v)", totals, events)
	}
	d := totals.SignatureDrafts[0]
	if d.Path != "/reports/export/{num}" || d.Count != 2 || d.Phase != PhaseRecon {
		t.Fatalf("draft = %+v", d)
	}
	if !strings.Contains(d.YAML, "# Kampanya camp1: 2 kez görüldü, faz: Keşif") {
		t.Fatalf("description missing campaign/count/phase:\n%s", d.YAML)
	}
	var out strings.Builder
	Describe(&out, s, events)
	for _, want := range []string{"İmza önerileri", `"/reports/export/{num}"`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("campaign detail missing %q:\n%s", want, out.String())
		}
	}
}
