package intel

import (
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"io/fs"
	"regexp"
	"strings"
)

type Rules struct {
	Revision      string
	Revisions     map[string]string `yaml:"-"`
	Version       int
	Paths, Agents []string
	Weights       map[string]int
	Sequences     []Sequence
}

const MaxSequences = 96

var revision = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Sequence matches existing behavioral signals, never raw request values.
type Sequence struct {
	Name    string
	Signals []string
	Seconds int
	Weight  int
}

func Load(dir fs.FS) (Rules, error) {
	r := Rules{Version: 1, Weights: map[string]int{}, Revisions: map[string]string{}}
	files, err := fs.Glob(dir, "*.yaml")
	if err != nil {
		return r, err
	}
	for _, f := range files {
		b, err := fs.ReadFile(dir, f)
		if err != nil {
			return r, err
		}
		var p Rules
		d := yaml.NewDecoder(strings.NewReader(string(b)))
		d.KnownFields(true)
		if err = d.Decode(&p); err != nil || p.Version != 1 {
			return r, fmt.Errorf("invalid pack %s: %v", f, err)
		}
		if d.Decode(new(any)) != io.EOF {
			return r, fmt.Errorf("expected one document in %s", f)
		}
		if p.Revision != "" && !revision.MatchString(p.Revision) {
			return r, fmt.Errorf("invalid revision in %s", f)
		}
		r.Revisions[f] = p.Revision
		for _, s := range append(p.Paths, p.Agents...) {
			if s == "" {
				return r, fmt.Errorf("empty pattern in %s", f)
			}
		}
		r.Paths = append(r.Paths, p.Paths...)
		r.Agents = append(r.Agents, p.Agents...)
		r.Sequences = append(r.Sequences, p.Sequences...)
		for k, v := range p.Weights {
			if _, ok := r.Weights[k]; ok || v < 0 || v > 100 {
				return r, fmt.Errorf("invalid or repeated weight %s", k)
			}
			r.Weights[k] = v
		}
	}
	if r.Weights["canary"] != 100 {
		return r, fmt.Errorf("missing mandatory canary weight")
	}
	if len(r.Sequences) > MaxSequences {
		return r, fmt.Errorf("too many sequences")
	}
	names := map[string]bool{}
	for _, seq := range r.Sequences {
		if _, collision := r.Weights[seq.Name]; collision || names[seq.Name] || seq.Name == "" || len(seq.Name) > 48 || len(seq.Signals) < 2 || len(seq.Signals) > 6 || seq.Seconds < 1 || seq.Seconds > 3600 || seq.Weight < 1 || seq.Weight > 100 {
			return r, fmt.Errorf("invalid or repeated sequence %q", seq.Name)
		}
		names[seq.Name] = true
		for _, signal := range seq.Signals {
			if _, ok := r.Weights[signal]; !ok {
				return r, fmt.Errorf("unknown signal %q", signal)
			}
		}
	}
	return r, nil
}
