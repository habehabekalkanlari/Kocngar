// Package inventory summarizes local OpenAPI documents for operator comparison.
package inventory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

const (
	maxBytes     = 8 << 20
	maxEndpoints = 10000
)

type Summary struct {
	Endpoints int    `json:"endpoints"`
	Public    int    `json:"public"`
	Auth      int    `json:"auth"`
	Read      int    `json:"read"`
	Write     int    `json:"write"`
	Digest    string `json:"digest"`
}

var (
	version    = regexp.MustCompile(`^3\.[0-9]+\.[0-9]+$`)
	parameter  = regexp.MustCompile(`\{[^/{}]+\}`)
	errInvalid = errors.New("invalid OpenAPI v3 JSON inventory")
	errLimit   = errors.New("OpenAPI inventory limit exceeded")
)

type object = map[string]json.RawMessage

// Inspect reads one regular file. Errors and results omit input names and values.
func Inspect(path string) (Summary, error) {
	unreadable := errors.New("cannot read OpenAPI file")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Summary{}, unreadable
	}
	if info.Size() > maxBytes {
		return Summary{}, errLimit
	}
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, unreadable
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return Summary{}, unreadable
	}
	if len(data) > maxBytes {
		return Summary{}, errLimit
	}
	var doc, paths object
	var v string
	if json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["openapi"], &v) != nil ||
		!version.MatchString(v) || json.Unmarshal(doc["paths"], &paths) != nil || paths == nil {
		return Summary{}, errInvalid
	}
	inherited, err := requiresAuth(doc["security"], false)
	if err != nil {
		return Summary{}, err
	}
	var s Summary
	var rows []string
	for route, raw := range paths {
		if strings.HasPrefix(route, "x-") {
			continue
		}
		var item object
		if !strings.HasPrefix(route, "/") || json.Unmarshal(raw, &item) != nil || item == nil {
			return Summary{}, errInvalid
		}
		if item["$ref"] != nil {
			return Summary{}, errors.New("referenced path items are unsupported")
		}
		normalized := parameter.ReplaceAllString(route, "{}")
		for method, value := range item {
			access := "write"
			switch method {
			case "get", "head", "options", "trace":
				access = "read"
			case "put", "post", "patch", "delete":
			case "summary", "description", "parameters", "servers":
				continue
			default:
				if strings.HasPrefix(method, "x-") {
					continue
				}
				return Summary{}, errInvalid
			}
			if s.Endpoints >= maxEndpoints {
				return Summary{}, errLimit
			}
			var op object
			if json.Unmarshal(value, &op) != nil || op == nil || op["$ref"] != nil {
				return Summary{}, errInvalid
			}
			auth, err := requiresAuth(op["security"], inherited)
			if err != nil {
				return Summary{}, err
			}
			s.Endpoints++
			if auth {
				s.Auth++
			}
			if access == "read" {
				s.Read++
			}
			row, _ := json.Marshal([]any{normalized, method, auth, access})
			rows = append(rows, string(row))
		}
	}
	s.Public = s.Endpoints - s.Auth
	s.Write = s.Endpoints - s.Read
	sort.Strings(rows)
	sum := sha256.Sum256([]byte(strings.Join(rows, "\n")))
	s.Digest = hex.EncodeToString(sum[:])
	return s, nil
}

func requiresAuth(raw json.RawMessage, inherited bool) (bool, error) {
	if raw == nil {
		return inherited, nil
	}
	var alternatives []map[string][]*string
	if json.Unmarshal(raw, &alternatives) != nil || alternatives == nil {
		return false, errInvalid
	}
	required := len(alternatives) > 0
	for _, requirement := range alternatives {
		if requirement == nil {
			return false, errInvalid
		}
		if len(requirement) == 0 {
			required = false // Anonymous access is an alternative.
		}
		for scheme, scopes := range requirement {
			if scheme == "" || scopes == nil {
				return false, errInvalid
			}
			for _, scope := range scopes {
				if scope == nil {
					return false, errInvalid
				}
			}
		}
	}
	return required, nil
}
