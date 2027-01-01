package tests

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/signatures"
)

var turkishHardPaths = []string{
	"/.env.production", "/.env.bak", "/wp-config.php", "/config.php",
	"/.git/config", "/phpinfo.php", "/info.php", "/yedek.zip",
	"/yedek.sql", "/veritabani.sql", "/db.sql", "/backup.sql",
	"/site.zip", "/www.zip", "/public_html.zip", "/phpmyadmin",
	"/pma", "/adminer.php", "/cpanel", "/webmail", "/wp-login.php",
	"/xmlrpc.php", "/shell.php",
}

var turkishSoftPaths = []string{
	"/yonetim", "/yonetici", "/panel", "/admin-panel",
	"/giris", "/uye-girisi", "/kullanici-girisi", "/oturum-ac",
	"/kayit", "/uye-ol", "/kaydol",
	"/sifremi-unuttum", "/sifre-sifirla", "/parola-sifirla",
	"/yedek", "/yedekler",
}

func turkishRules(t *testing.T) intel.Rules {
	t.Helper()
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func turkishEngine(rules intel.Rules) *engine.Engine {
	return &engine.Engine{
		Rules: rules, Mode: "decoy",
		Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90},
		Key:    []byte("turkish-test"),
	}
}

func turkishDecide(e *engine.Engine, path string, status int) engine.Decision {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("User-Agent", "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36")
	d := e.Decide(r, "")
	e.Feedback(d.ID, status)
	return d
}

func TestTurkishHardPathsAreSensitive(t *testing.T) {
	rules := turkishRules(t)
	for _, path := range turkishHardPaths {
		t.Run(path, func(t *testing.T) {
			d := turkishDecide(turkishEngine(rules), path, 404)
			if !slices.Contains(d.Signals, "sensitive") {
				t.Fatalf("%s did not produce sensitive: %+v", path, d)
			}
		})
	}
}

func TestTurkishShortPrefixesDoNotCatchLegitimatePaths(t *testing.T) {
	rules := turkishRules(t)
	for _, path := range []string{"/pmap", "/pma-magaza", "/phpmyadmin-docs", "/cpanel-guide", "/webmailer"} {
		d := turkishDecide(turkishEngine(rules), path, 200)
		if slices.Contains(d.Signals, "sensitive") {
			t.Fatalf("legitimate path %s was classified sensitive: %+v", path, d)
		}
	}
}

func TestTurkishSoftPathsDoNotScoreOrSensitive(t *testing.T) {
	rules := turkishRules(t)
	for _, path := range append([]string{"/giris", "/panel", "/kayit"}, turkishSoftPaths...) {
		d := turkishDecide(turkishEngine(rules), path, 200)
		if slices.Contains(d.Signals, "sensitive") || d.Score != 0 {
			t.Fatalf("soft path %s scored or produced sensitive: %+v", path, d)
		}
	}
}

func TestTurkishNormalJourneyNotDiverted(t *testing.T) {
	e := turkishEngine(turkishRules(t))
	for _, path := range []string{"/", "/giris", "/panel"} {
		d := turkishDecide(e, path, 200)
		if d.State == "decoy" || d.State == "burn" {
			t.Fatalf("normal Turkish journey diverted at %s: %+v", path, d)
		}
	}
}

func TestTurkishSequencesDefined(t *testing.T) {
	rules := turkishRules(t)
	want := map[string][]string{
		"yedek_then_giris":         {"snapshot", "login"},
		"panel_then_environment":   {"panel", "environment"},
		"giris_then_panel":         {"login", "panel"},
		"environment_then_yonetim": {"environment", "panel"},
	}
	found := map[string]intel.Sequence{}
	for _, seq := range rules.Sequences {
		found[seq.Name] = seq
	}
	for name, signals := range want {
		seq, ok := found[name]
		if !ok {
			t.Fatalf("missing sequence %s", name)
		}
		if !slices.Equal(seq.Signals, signals) || seq.Weight < 14 || seq.Weight > 26 || seq.Seconds < 5 || seq.Seconds > 15 {
			t.Fatalf("invalid sequence %s: %+v", name, seq)
		}
	}
}

func TestTurkishHardPathPlusSequenceStaysBelowDecoy(t *testing.T) {
	rules := turkishRules(t)
	scenarios := []struct {
		name  string
		paths []string
	}{
		{"yedek_then_giris", []string{"/.env.production", "/yedek", "/giris"}},
		{"panel_then_environment", []string{"/panel", "/.env"}},
		{"giris_then_panel", []string{"/.env.production", "/giris", "/panel"}},
		{"environment_then_yonetim", []string{"/.env", "/yonetim"}},
	}
	for _, tc := range scenarios {
		t.Run(tc.name, func(t *testing.T) {
			e := turkishEngine(rules)
			var d engine.Decision
			for _, path := range tc.paths {
				d = turkishDecide(e, path, 200)
			}
			if d.Score >= 70 || d.State == "decoy" || d.State == "burn" {
				t.Fatalf("hard path plus %s crossed decoy threshold: %+v", tc.name, d)
			}
			if !slices.Contains(d.Signals, tc.name) && !slices.Contains(d.Evidence, tc.name) {
				t.Fatalf("sequence %s did not fire: %+v", tc.name, d)
			}
		})
	}
}
