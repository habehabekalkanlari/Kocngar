package decoy

import (
	"strings"
	"testing"
)

func TestMarkerPrefixKoc(t *testing.T) {
	key := []byte("marker-prefix-key")
	res := Render(key, view("/api", 1))
	if !strings.Contains(res.Body, "koc_") || strings.Contains(res.Body, "a"+"f_") {
		t.Fatalf("unexpected marker prefix in body: %s", res.Body)
	}
	if Source(key, res.Body) == "" {
		t.Fatal("new marker prefix not accepted")
	}
}
