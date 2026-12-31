package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
)

func TestModuleSumsAndReplacements(t *testing.T) {
	info := &debug.BuildInfo{Deps: []*debug.Module{
		{Path: "example.org/a", Version: "v1.0.0", Sum: "h1:original"},
		{Path: "example.org/b", Version: "v1.1.0", Sum: "h1:unused",
			Replace: &debug.Module{Path: "example.org/fork", Version: "v1.2.0", Sum: "h1:fork"}},
		{Path: "example.org/c", Replace: &debug.Module{Path: "../local"}},
	}}
	c := inventory(info, "app", "v1", "").Components
	if len(c) != 4 || c[1].Version != "v1.0.0" || len(c[1].Hashes) != 0 ||
		c[1].Properties[0] != (property{"go:sum", "h1:original"}) ||
		c[2].Name != "example.org/fork" || c[2].Version != "v1.2.0" ||
		c[2].Properties[1].Value != "h1:fork" ||
		c[3].Version != "" || len(c[3].Properties) != 1 {
		t.Fatalf("unexpected inventory: %+v", c)
	}
}

func TestBinaryInventory(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "app")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeSBOM(path, "v1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path + ".cdx.json")
	if err != nil {
		t.Fatal(err)
	}
	var b bom
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	app := b.Metadata.Component
	if b.Format != "CycloneDX" || app.Version != "v1" || app.Name != "app" ||
		app.Hashes[0] != (hash{"SHA-256", fmt.Sprintf("%x", sha256.Sum256(data))}) ||
		b.Components[0].Name != "stdlib" || b.Components[0].Version != runtime.Version() {
		t.Fatalf("unexpected SBOM: %s", raw)
	}
}
