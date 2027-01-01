package tests

import (
	"io/fs"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/signatures"
	"go.yaml.in/yaml/v3"
)

const cloudIdentityPack = "bulut-kimlik.yaml"

var cloudIdentityPaths = []string{
	"/.azure/",
	"/.config/gcloud/",
	"/latest/meta-data/",
	"/metadata/instance",
	"/computemetadata/",
	"/adfs/ls/",
	"/adfs/services/trust",
	"/owa/",
	"/ecp/",
	"/autodiscover/autodiscover.xml",
	"/realms/",
	"/auth/realms/",
	"/remote/login",
	"/global-protect/login.esp",
	"/+cscoe+/logon.html",
	"/dana-na/auth/",
	"/sslvpn/",
}

var cloudIdentityInnocent = map[string]string{
	"/.azure/":                       "/azure-hakkinda",
	"/.config/gcloud/":               "/.config/gcloud-gecmis",
	"/latest/meta-data/":             "/latest/meta-data-rehberi",
	"/metadata/instance":             "/metadata/instance-rehberi",
	"/computemetadata/":              "/computemetadata-rehberi",
	"/adfs/ls/":                      "/adfs/ls-rehberi",
	"/adfs/services/trust":           "/adfs/services/trust-rehberi",
	"/owa/":                          "/owa-hakkinda",
	"/ecp/":                          "/ecp-hakkinda",
	"/autodiscover/autodiscover.xml": "/autodiscover/autodiscover-rehberi",
	"/realms/":                       "/realms-hakkinda",
	"/auth/realms/":                  "/auth/realms-hakkinda",
	"/remote/login":                  "/remote/login-rehberi",
	"/global-protect/login.esp":      "/global-protect/login-rehberi",
	"/+cscoe+/logon.html":            "/+cscoe+/logon-rehberi",
	"/dana-na/auth/":                 "/dana-na/auth-hakkinda",
	"/sslvpn/":                       "/sslvpn-hakkinda",
}

type signaturePack struct {
	Version int
	Paths   []string
}

func readSignaturePack(t *testing.T, name string) signaturePack {
	t.Helper()
	b, err := fs.ReadFile(signatures.Files, name)
	if err != nil {
		t.Fatal(err)
	}
	var p signaturePack
	if err := yaml.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCloudIdentityPackPaths(t *testing.T) {
	pack := readSignaturePack(t, cloudIdentityPack)
	if pack.Version != 1 {
		t.Fatalf("version = %d, want 1", pack.Version)
	}
	got := slices.Clone(pack.Paths)
	want := slices.Clone(cloudIdentityPaths)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func TestCloudIdentityPackHasNoOverlap(t *testing.T) {
	pack := readSignaturePack(t, cloudIdentityPack)
	files, err := fs.Glob(signatures.Files, "*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file == cloudIdentityPack {
			continue
		}
		other := readSignaturePack(t, file)
		for _, old := range other.Paths {
			for _, path := range pack.Paths {
				if path == old || engine.PathMatches(path, old) || engine.PathMatches(old, path) {
					t.Errorf("%s path %q overlaps %s path %q", cloudIdentityPack, path, file, old)
				}
			}
		}
	}
}

func TestCloudIdentityPackMatches(t *testing.T) {
	rules, err := intel.Load(signatures.Files)
	if err != nil {
		t.Fatal(err)
	}
	pack := readSignaturePack(t, cloudIdentityPack)
	for _, path := range pack.Paths {
		t.Run(path, func(t *testing.T) {
			innocent, ok := cloudIdentityInnocent[path]
			if !ok {
				t.Fatalf("missing innocent fixture for %q", path)
			}
			for _, tc := range []struct {
				path string
				want bool
			}{
				{path, true},
				{innocent, false},
			} {
				e := &engine.Engine{
					Rules: rules, Mode: "observe",
					Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90},
					Key:    []byte("cloud-identity-test"),
				}
				r := httptest.NewRequest("GET", tc.path, nil)
				r.Header.Set("User-Agent", "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36")
				d := e.Decide(r, "")
				if got := slices.Contains(d.Signals, "sensitive"); got != tc.want {
					t.Fatalf("GET %s sensitive = %v, want %v: %+v", tc.path, got, tc.want, d)
				}
			}
		})
	}
	for _, path := range []string{"/computeMetadata/instance", "/+CSCOE+/logon.html"} {
		t.Run("mixed case "+path, func(t *testing.T) {
			e := &engine.Engine{
				Rules: rules, Mode: "observe",
				Limits: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90},
				Key:    []byte("cloud-identity-test"),
			}
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("User-Agent", "Mozilla/5.0 Chrome/131.0.0.0 Safari/537.36")
			if d := e.Decide(r, ""); !slices.Contains(d.Signals, "sensitive") {
				t.Fatalf("GET %s did not match: %+v", path, d)
			}
		})
	}
}
