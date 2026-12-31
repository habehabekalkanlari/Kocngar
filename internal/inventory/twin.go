package inventory

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

type twinMethods map[string]string
type twinRoutes map[string]twinMethods
type twinShapes map[uint32]twinRoutes

// Twin is an immutable index of local OpenAPI route shapes.
type Twin struct {
	index map[int]twinShapes
	count int
}

// Count reports the number of declared method/path pairs.
func (t *Twin) Count() int {
	if t == nil {
		return 0
	}
	return t.count
}

// LoadTwin reads one local file and never follows OpenAPI references.
func LoadTwin(path string) (*Twin, error) {
	unreadable := errors.New("cannot read local OpenAPI file")
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") {
		return nil, unreadable
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, unreadable
	}
	if info.Size() > maxBytes {
		return nil, errLimit
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, unreadable
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, unreadable
	}
	if len(data) > maxBytes {
		return nil, errLimit
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil, errInvalid
	}
	doc := twinObject(data)
	var v string
	paths := twinObject(doc["paths"])
	if json.Unmarshal(doc["openapi"], &v) != nil || !version.MatchString(v) || paths == nil {
		return nil, errInvalid
	}
	t := &Twin{index: make(map[int]twinShapes)}
	for route, raw := range paths {
		if strings.HasPrefix(route, "x-") {
			continue
		}
		if err := t.add(route, twinObject(raw)); err != nil {
			return nil, err
		}
	}
	if t.count == 0 {
		return nil, errInvalid
	}
	for _, shapes := range t.index {
		if overlaps(shapes) {
			return nil, errInvalid
		}
	}
	return t, nil
}

// Reject duplicate structural keys instead of accepting the last declaration.
func twinObject(raw []byte) object {
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	out := object{}
	for d.More() {
		tok, err := d.Token()
		key, ok := tok.(string)
		var val json.RawMessage
		if err != nil || !ok || out[key] != nil || d.Decode(&val) != nil {
			return nil
		}
		out[key] = val
	}
	return out
}

func twinParts(path string) []string {
	if len(path) > 4096 || !strings.HasPrefix(path, "/") || strings.Count(path, "/") > 32 ||
		!utf8.ValidString(path) || strings.ContainsAny(path, "?#%\\") {
		return nil
	}
	if path == "/" {
		return []string{}
	}
	for _, r := range path {
		if r <= ' ' || r == 127 {
			return nil
		}
	}
	parts := strings.Split(path[1:], "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return nil
		}
	}
	return parts
}

func (t *Twin) add(route string, item object) error {
	parts := twinParts(route)
	if parts == nil || item == nil {
		return errInvalid
	}
	var mask uint32
	names := map[string]bool{}
	for i, p := range parts {
		if !strings.ContainsAny(p, "{}") {
			continue
		}
		if len(p) < 3 || p[0] != '{' || p[len(p)-1] != '}' ||
			strings.ContainsAny(p[1:len(p)-1], "{}") || names[p] {
			return errInvalid
		}
		names[p] = true
		mask |= 1 << i
	}
	methods := twinMethods{}
	for method, raw := range item {
		switch method {
		case "get", "head", "options", "trace", "put", "post", "patch", "delete":
		case "summary", "description", "parameters", "servers":
			continue
		default:
			if strings.HasPrefix(method, "x-") {
				continue
			}
			return errInvalid
		}
		if op := twinObject(raw); op == nil || op["$ref"] != nil {
			return errInvalid
		}
		t.count++
		if t.count > maxEndpoints {
			return errLimit
		}
		methods[strings.ToUpper(method)] = twinKind(method, parts)
	}
	if len(methods) == 0 {
		return errInvalid
	}
	shapes := t.index[len(parts)]
	if shapes == nil {
		shapes = make(twinShapes)
		t.index[len(parts)] = shapes
	}
	if shapes[mask] == nil {
		shapes[mask] = make(twinRoutes)
		if len(shapes) > 16 {
			return errLimit
		}
	}
	key := shapeKey(parts, mask)
	if shapes[mask][key] != nil {
		return errInvalid
	}
	shapes[mask][key] = methods
	return nil
}

func twinKind(method string, parts []string) string {
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		switch strings.ToLower(last) {
		case "me", "self", "whoami", "profile":
			return "identity"
		}
		if strings.HasPrefix(last, "{") {
			return "item"
		}
	}
	switch method {
	case "post", "put", "patch", "delete":
		return "action"
	}
	return "collection"
}

func shapeKey(parts []string, mask uint32) string {
	var b strings.Builder
	for i, part := range parts {
		b.WriteByte('/')
		if mask&(1<<i) == 0 {
			b.WriteString(part)
		}
	}
	return b.String()
}

// Two templates intersect iff their literals agree at every position
// fixed by both. Compare projected keys rather than all pairs of routes.
func overlaps(shapes twinShapes) bool {
	for a, left := range shapes {
		for b, right := range shapes {
			if a == 0 || a >= b {
				continue
			}
			seen := make(map[string]bool, len(left))
			for key := range left {
				seen[shapeKey(strings.Split(key[1:], "/"), a|b)] = true
			}
			for key := range right {
				if seen[shapeKey(strings.Split(key[1:], "/"), a|b)] {
					return true
				}
			}
		}
	}
	return false
}

// Match returns only a synthetic category. Literal paths take precedence
// over templates, including when the literal lacks the requested method.
func (t *Twin) Match(method, path string) (string, bool) {
	if t == nil || len(method) > 7 {
		return "", false
	}
	parts := twinParts(path)
	if parts == nil || strings.ContainsAny(path, "{}") {
		return "", false
	}
	shapes := t.index[len(parts)]
	if methods := shapes[0][shapeKey(parts, 0)]; methods != nil {
		kind, ok := methods[method]
		return kind, ok
	}
	for mask, routes := range shapes {
		if mask != 0 {
			if kind, ok := routes[shapeKey(parts, mask)][method]; ok {
				return kind, true
			}
		}
	}
	return "", false
}
