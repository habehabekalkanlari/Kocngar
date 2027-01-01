package tests

import (
	"os"
	"strings"
	"testing"
)

func TestRebrandFiles(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	readme := read("../README.md")
	head := readme
	if len(head) > 800 {
		head = head[:800]
	}
	for _, want := range []string{
		"# Koçngar",
		"Koçngar, saenel/ArtexFight projesinin fork'udur (MIT).",
		"KOCNGAR-SPEC.md",
		"docs/logo.png",
	} {
		if !strings.Contains(readme, want) {
			t.Fatalf("README missing %q", want)
		}
	}
	if !strings.Contains(head, "Koçngar, saenel/ArtexFight projesinin fork'udur (MIT).") {
		t.Fatal("fork notice must be at the top of README")
	}
	if _, err := os.Stat("../docs/logo.png"); os.IsNotExist(err) {
		if strings.Contains(readme, "](docs/logo.png)") || strings.Contains(readme, "<img") {
			t.Fatal("missing logo must not render a broken image")
		}
	}

	if _, err := os.Stat("../ArtexFight-SPEC.md"); !os.IsNotExist(err) {
		t.Fatalf("old spec still exists: %v", err)
	}
	spec := read("../KOCNGAR-SPEC.md")
	if !strings.HasPrefix(spec, "# Koçngar — developer specification") {
		t.Fatalf("unexpected spec heading: %q", strings.SplitN(spec, "\n", 2)[0])
	}
	if strings.Contains(readme, "ArtexFight-SPEC.md") {
		t.Fatal("README still links old spec")
	}

	ignore := read("../.gitignore")
	if !strings.Contains(ignore, "/kocngar\n") {
		t.Fatalf("missing /kocngar in .gitignore: %q", ignore)
	}

	main := read("../cmd/artexfight/main.go")
	for _, want := range []string{
		`fmt.Println("Koçngar", version)`,
		`log.Printf("Koçngar %s ready | mode: %s | origin: %s | alerts enabled: %t"`,
	} {
		if !strings.Contains(main, want) {
			t.Fatalf("cmd/artexfight/main.go missing %q", want)
		}
	}
}
