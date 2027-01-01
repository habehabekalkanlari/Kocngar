package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPhaseClassification(t *testing.T) {
	for _, tc := range []struct {
		name    string
		path    string
		signals []string
		want    string
	}{
		{"unknown path defaults to recon", "/unlisted", nil, PhaseRecon},
		{"scanning is recon", "/robots.txt", []string{"recon", "tooling"}, PhaseRecon},
		{"sensitive probe is recon", "/.env", []string{"sensitive"}, PhaseRecon},
		{"login attempt is exploit", "/login", []string{"auth_failures"}, PhaseExploit},
		{"upload is exploit", "/upload/avatar", nil, PhaseExploit},
		{"privilege escalation is exploit", "/wp-admin", nil, PhaseExploit},
		{"injection probe is exploit", "/api/search", []string{"ssrf_probe"}, PhaseExploit},
		{"approval page is post-exploit", "/approval", nil, PhasePost},
		{"history page is post-exploit", "/history", nil, PhasePost},
		{"archive page is post-exploit", "/archive/koc_demo", nil, PhasePost},
		{"fake world progress is post-exploit", "/api/orders?page=2", nil, PhasePost},
		{"marker tracking is post-exploit", "/unlisted", []string{"canary"}, PhasePost},
		{"furthest phase wins on mixed signals", "/login", []string{"recon", "auth_failures", "canary"}, PhasePost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Phase(tc.path, tc.signals); got != tc.want {
				t.Fatalf("Phase(%q, %v) = %q, want %q", tc.path, tc.signals, got, tc.want)
			}
		})
	}
}

func TestCampaignPhaseFurthest(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id, route string, signals []string, at time.Time) {
		e := Event{At: at}
		e.ID, e.Step, e.State, e.Route, e.Signals = id, 1, "decoy", route, signals
		l.Add(e)
	}
	add("recon", "unknown", nil, base)
	add("mixed", "backup", []string{"sensitive"}, base)
	add("mixed", "login", []string{"auth_failures"}, base.Add(time.Second))
	add("mixed", "approval", nil, base.Add(2*time.Second))
	add("exploit", "login", []string{"auth_failures"}, base)
	l.Close()
	s, _ := l.Read("")
	for id, want := range map[string]string{"recon": PhaseRecon, "exploit": PhaseExploit, "mixed": PhasePost} {
		if got := s.Campaigns[id].Phase; got != want {
			t.Errorf("%s: Phase = %q, want %q", id, got, want)
		}
	}
	var out strings.Builder
	Describe(&out, s, nil)
	if !strings.Contains(out.String(), "Faz: İçeride") {
		t.Fatalf("campaign detail missing phase: %s", out.String())
	}
}

func TestCredentialAndIdentityPathsAreExploit(t *testing.T) {
	for _, path := range []string{
		"/.aws/credentials",
		"/.azure/config",
		"/.config/gcloud/application_default_credentials.json",
		"/latest/meta-data/iam/security-credentials/",
		"/metadata/instance?api-version=2021-02-01",
		"/computeMetadata/v1/instance/",
		"/adfs/ls/?wa=wsignin1.0",
		"/adfs/services/trust",
		"/owa/auth/logon.aspx",
		"/ecp/auth/login",
		"/autodiscover/autodiscover.xml",
		"/realms/master",
		"/auth/realms/master",
		"/remote/login",
		"/global-protect/login.esp",
		"/+CSCOE+/logon.html",
		"/dana-na/auth/url_default/welcome.cgi",
		"/sslvpn/Login",
	} {
		if got := Phase(path, nil); got != PhaseExploit {
			t.Errorf("Phase(%q, nil) = %q, want %q", path, got, PhaseExploit)
		}
	}
	for _, path := range []string{"/owa-hakkinda", "/ecp-yardim", "/sslvpn-hakkinda"} {
		if got := Phase(path, nil); got != PhaseRecon {
			t.Errorf("Phase(%q, nil) = %q, want %q", path, got, PhaseRecon)
		}
	}
}

func TestLegacyRecordWithoutPhaseDefaultsToRecon(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	line, err := json.Marshal(map[string]any{
		"At": now, "ID": "old", "Route": "login", "Signals": []string{"auth_failures"}, "State": "decoy", "Step": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, now.Format(time.DateOnly)+".jsonl"), append(line, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	l := Open(dir, Alerts{})
	defer l.Close()
	s, _ := l.Read("")
	c := s.Campaigns["old"]
	if c == nil || c.Phase != PhaseRecon {
		t.Fatalf("legacy campaign phase = %+v, want Keşif", c)
	}
}
