// Command sbom writes a CycloneDX inventory beside each Go release binary.
package main

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
)

type property struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type hash struct {
	Algorithm string `json:"alg"`
	Content   string `json:"content"`
}

type component struct {
	Type       string     `json:"type"`
	Name       string     `json:"name"`
	Version    string     `json:"version,omitempty"`
	Hashes     []hash     `json:"hashes,omitempty"`
	Properties []property `json:"properties,omitempty"`
}

type bom struct {
	Format      string `json:"bomFormat"`
	SpecVersion string `json:"specVersion"`
	Version     int    `json:"version"`
	Metadata    struct {
		Component component `json:"component"`
	} `json:"metadata"`
	Components []component `json:"components"`
}

func inventory(info *debug.BuildInfo, name, version, digest string) bom {
	b := bom{Format: "CycloneDX", SpecVersion: "1.5", Version: 1}
	b.Metadata.Component = component{
		Type: "application", Name: name, Version: version,
		Hashes: []hash{{"SHA-256", digest}},
		Properties: []property{
			{"go:module", info.Main.Path},
			{"go:package", info.Path},
		},
	}
	b.Components = append(b.Components, component{
		Type: "library", Name: "stdlib", Version: info.GoVersion,
	})
	for _, dep := range info.Deps {
		var props []property
		if dep.Replace != nil {
			props = append(props, property{"go:replaces", dep.Path + "@" + dep.Version})
			dep = dep.Replace
		}
		// Go sums cover a canonical file tree, not the module archive bytes.
		if dep.Sum != "" {
			props = append(props, property{"go:sum", dep.Sum})
		}
		b.Components = append(b.Components, component{
			Type: "library", Name: dep.Path, Version: dep.Version, Properties: props,
		})
	}
	return b
}

func writeSBOM(path, version string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := buildinfo.Read(f)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	b := inventory(info, filepath.Base(path), version, fmt.Sprintf("%x", h.Sum(nil)))
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path+".cdx.json", append(data, '\n'), 0644)
}

func main() {
	if len(os.Args) < 4 {
		log.Fatal("usage: sbom VERSION DIRECTORY BINARY ...")
	}
	for _, name := range os.Args[3:] {
		if err := writeSBOM(filepath.Join(os.Args[2], name), os.Args[1]); err != nil {
			log.Fatalf("%s: %v", name, err)
		}
	}
}
