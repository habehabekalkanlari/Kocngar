package intel

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func signaturePacks(extra string) fstest.MapFS {
	return fstest.MapFS{
		"custom.yaml": {Data: []byte(extra)},
		"generic.yaml": {Data: []byte(`version: 1
weights: {canary: 100, recon: 24, sensitive: 28}
sequences:
  - {name: probe, signals: [recon, sensitive], seconds: 1, weight: 1}
`)},
	}
}

func TestLoadSequences(t *testing.T) {
	name := strings.Repeat("a", 48)
	got, err := Load(signaturePacks(`version: 1
sequences:
  - name: ` + name + `
    signals: [sensitive, recon, recon, sensitive, recon, canary]
    seconds: 30
    weight: 100
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Sequence{
		{Name: name, Signals: []string{"sensitive", "recon", "recon", "sensitive", "recon", "canary"}, Seconds: 30, Weight: 100},
		{Name: "probe", Signals: []string{"recon", "sensitive"}, Seconds: 1, Weight: 1},
	}
	if !reflect.DeepEqual(got.Sequences, want) {
		t.Fatalf("sequences = %#v, want %#v", got.Sequences, want)
	}
}

func TestLoadInvalidSequence(t *testing.T) {
	const valid = `{name: scan, signals: [recon, sensitive], seconds: 10, weight: 20}`
	for _, tc := range []struct{ name, old, replacement string }{
		{"empty name", "scan", `""`},
		{"long name", "scan", strings.Repeat("a", 49)},
		{"duplicate across packs", "scan", "probe"},
		{"duplicate within pack", valid, valid + "\n  - " + valid},
		{"weight collision", "scan", "recon"},
		{"too few signals", "recon, sensitive", "recon"},
		{"too many signals", "recon, sensitive", "recon, sensitive, recon, sensitive, recon, sensitive, recon"},
		{"unknown signal", "sensitive", "missing"},
		{"short window", "10", "0"},
		{"long window", "10", "3601"},
		{"zero weight", "20", "0"},
		{"excess weight", "20", "101"},
		{"unknown field", "weight: 20", "weight: 20, typo: 1"},
		{"duplicate field", "weight: 20", "weight: 20, weight: 21"},
		{"wrong type", "[recon, sensitive]", "recon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seq := strings.Replace(valid, tc.old, tc.replacement, 1)
			if _, err := Load(signaturePacks("version: 1\nsequences:\n  - " + seq)); err == nil {
				t.Fatalf("accepted invalid sequence: %s", seq)
			}
		})
	}
}

func TestLoadSequenceLimitAcrossPacks(t *testing.T) {
	var pack strings.Builder
	pack.WriteString("version: 1\nsequences:\n")
	// The generic pack contributes one more sequence.
	for i := 1; i <= MaxSequences; i++ {
		fmt.Fprintf(&pack, "  - {name: scan%d, signals: [recon, sensitive], seconds: 5, weight: 10}\n", i)
		if i == MaxSequences-1 {
			if _, err := Load(signaturePacks(pack.String())); err != nil {
				t.Fatalf("at limit: %v", err)
			}
		}
	}
	if _, err := Load(signaturePacks(pack.String())); err == nil {
		t.Fatal("accepted too many sequences")
	}
}

func TestLoadStrictYAML(t *testing.T) {
	for name, pack := range map[string]string{
		"malformed":              "version: 1\npaths: [",
		"unknown field":          "version: 1\npath: [/admin]",
		"duplicate key":          "version: 1\nversion: 1",
		"unsupported version":    "version: 2",
		"multiple documents":     "version: 1\n---\nversion: 1",
		"malformed trailing doc": "version: 1\n---\n[",
		"duplicate weight":       "version: 1\nweights: {custom: 1, custom: 2}",
		"weight across packs":    "version: 1\nweights: {recon: 10}",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(signaturePacks(pack)); err == nil {
				t.Fatalf("accepted invalid pack: %q", pack)
			}
		})
	}
}
