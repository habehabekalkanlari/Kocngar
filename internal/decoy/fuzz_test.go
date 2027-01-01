package decoy

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/saenel/ArtexFight/internal/engine"
)

func FuzzRender(f *testing.F) {
	f.Add("admin", "docs", "demo", `</p><script>alert(1)</script>`, 8, -1, false)
	f.Add("repo", "api", "test", "note\r\nextra", 12, 1000, false)
	f.Add("api", "", "test", "ready", 4, 1, false)
	f.Add("approval", "admin", "", "", 9, 0, true)
	f.Add("archive", "", "", "", 11, 0, false)
	key := []byte("synthetic-render-key")
	f.Fuzz(func(t *testing.T, route, theme, id, note string, step, page int, post bool) {
		if len(route) > 64 || len(theme) > 64 || len(id) > 256 || len(note) > 1024 {
			return
		}
		v := View{Page: page, Post: post, Fiction: note}
		v.Route, v.Theme, v.ID, v.Step = route, theme, id, int(uint16(step))
		got := Render(key, v)
		if got != Render(key, v) {
			t.Fatal("non-deterministic render")
		}
		if len(got.Body) > 32<<10 || !utf8.ValidString(got.Body) || strings.ContainsAny(got.Body, "\x00\r") {
			t.Fatal("unsafe response body")
		}
		switch got.Type {
		case "application/json":
			if !json.Valid([]byte(got.Body)) {
				t.Fatal("invalid JSON")
			}
		case "text/html", "text/plain":
			// A note must never introduce markup or extra lines.
			v.Fiction = ""
			base := Render(key, v)
			for _, delim := range []string{"<", ">", "\n"} {
				if strings.Count(got.Body, delim) != strings.Count(base.Body, delim) {
					t.Fatal("note changed document structure")
				}
			}
		default:
			t.Fatal("unexpected content type")
		}
		if got.Code == 200 && Source(key, got.Body) == "" {
			t.Fatal("missing signed marker")
		}
	})
}

func FuzzSource(f *testing.F) {
	key := []byte("synthetic-marker-key")
	payload := "0123456789abcdef01234567_access_42"
	tag := "koc_" + payload + "_" + engine.Hash(key, "tag:"+payload)
	f.Add("", "")
	f.Add("?", "/")
	f.Add("é", "\u0301")
	f.Add("_", "-")
	f.Add(tag, "\xff")
	f.Fuzz(func(t *testing.T, left, right string) {
		if len(left) > 2048 || len(right) > 2048 {
			return
		}
		text := left + right
		if p := Source(key, text); p != "" {
			signed := "koc_" + p + "_" + engine.Hash(key, "tag:"+p)
			if !strings.Contains(text, signed) {
				t.Fatal("accepted unsigned payload")
			}
		}
		// Isolate adjacent runes so other markers cannot affect the result.
		l, _ := utf8.DecodeLastRuneInString(left)
		r, _ := utf8.DecodeRuneInString(right)
		want := payload
		for _, c := range []rune{l, r} {
			if c == '-' || c == '_' || unicode.In(c, unicode.L, unicode.N, unicode.M) {
				want = ""
			}
		}
		if Source(key, string(l)+tag+string(r)) != want {
			t.Fatal("incorrect marker boundary")
		}
		tampered := strings.Replace(tag, "_42_", "_43_", 1)
		if Source(key, string(l)+tampered+string(r)) != "" {
			t.Fatal("accepted modified payload")
		}
		if Source([]byte("different-key"), tag) != "" {
			t.Fatal("accepted wrong key")
		}
	})
}
