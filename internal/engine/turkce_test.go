package engine

import "testing"

func TestTurkishSoftRouteFeatures(t *testing.T) {
	soft := map[string]string{
		"/yonetim":          "panel",
		"/yonetici":         "panel",
		"/panel":            "panel",
		"/admin-panel":      "panel",
		"/giris":            "login",
		"/uye-girisi":       "login",
		"/kullanici-girisi": "login",
		"/oturum-ac":        "login",
		"/kayit":            "signup",
		"/uye-ol":           "signup",
		"/kaydol":           "signup",
		"/sifremi-unuttum":  "reset",
		"/sifre-sifirla":    "reset",
		"/parola-sifirla":   "reset",
		"/yedek":            "snapshot",
		"/yedekler":         "snapshot",
	}
	for path, want := range soft {
		if got := feature(path); got != want {
			t.Errorf("feature(%q) = %q, want %q", path, got, want)
		}
	}
	// Hard backup files stay sensitive; they must not be classified as soft snapshot routes.
	for _, path := range []string{"/yedek.zip", "/yedek.sql"} {
		if got := feature(path); got != "" {
			t.Errorf("feature(%q) = %q, want empty", path, got)
		}
	}
}
