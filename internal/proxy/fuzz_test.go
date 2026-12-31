package proxy

import (
	"net/http"
	"reflect"
	"testing"
)

func FuzzStripMetadata(f *testing.F) {
	f.Add("For", "192.0.2.1", uint64(0))
	f.Add("Proto", "https", ^uint64(0))
	f.Add("Url", "/example", uint64(0xaaaaaaaa))
	f.Fuzz(func(t *testing.T, suffix, value string, mask uint64) {
		if len(suffix) > 128 || len(value) > 2048 {
			return
		}
		want := http.Header{
			"Accept":          {"application/json", "text/plain"},
			"Authorization":   {"Bearer synthetic"},
			"X-Request-Id":    {value},
			"X-App-" + suffix: {value, "second"},
		}
		h := want.Clone()
		for _, name := range []string{
			"forwarded", "via", "x-real-ip", "x-af-peer", "af-edge-asn", "af-edge-ja4",
			"cf-connecting-ip", "x-http-method-override", "x-forwarded-" + suffix,
			"forwarded-" + suffix, "x-original-" + suffix, "x-rewrite-" + suffix,
		} {
			b := []byte(name)
			for i, c := range b {
				if mask&(1<<uint(i%64)) != 0 {
					if c == '-' {
						b[i] = '_'
					} else if c >= 'a' && c <= 'z' {
						b[i] -= 'a' - 'A'
					}
				}
			}
			h[string(b)] = []string{value, "spoofed"}
		}
		r := &http.Request{RemoteAddr: "192.0.2.10:1234", Header: h, Trailer: h.Clone()}
		var s Shield
		if !s.prepare(r, false) || r.RemoteAddr != "192.0.2.10:1234" {
			t.Fatal("metadata affected untrusted peer")
		}
		for _, fields := range []http.Header{r.Header, r.Trailer} {
			if !reflect.DeepEqual(fields, want) {
				t.Fatal("metadata survived or legitimate fields changed")
			}
			stripMetadata(fields)
			if !reflect.DeepEqual(fields, want) {
				t.Fatal("sanitization is not idempotent")
			}
		}
	})
}
