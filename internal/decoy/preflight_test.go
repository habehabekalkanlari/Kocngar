package decoy

import (
	"strings"
	"testing"
)

func TestCheckIsolation(t *testing.T) {
	if err := CheckIsolation(testKey, "", "a", "1", "api:8080", "admin", "deployment",
		"https://example.invalid", "invalid", "localhost", "127.0.0.1:9000"); err != nil {
		t.Fatal(err)
	}
}

func TestIsolationRejectsPlantedResponse(t *testing.T) {
	const planted = "synthetic-private-9284"
	v := view("/admin", 6)
	v.Fiction = planted
	r := Render(testKey, v)
	if !strings.Contains(r.Body, planted) {
		t.Fatal("missing test fixture")
	}
	if err := checkResponse(r, []string{planted}); err == nil || strings.Contains(err.Error(), planted) {
		t.Fatal("planted value missed or disclosed")
	}
}

func TestIsolationRejectsActiveContent(t *testing.T) {
	for _, r := range []Response{
		{Type: "application/json", Body: `{"url":"\u002f\u002fremote.test"}`},
		{Type: "text/plain", Body: "https://remote.test"},
		{Type: "text/html", Body: `<a href="//remote.test">link</a>`},
		{Type: "text/html", Body: `<p onclick="run()">click</p>`},
		{Type: "text/html", Body: `<script>alert(1)</script>`},
		{Type: "text/html\r\nLocation: /redirect"},
	} {
		if checkResponse(r, nil) == nil {
			t.Fatal("unsafe response passed isolation check")
		}
	}
}
