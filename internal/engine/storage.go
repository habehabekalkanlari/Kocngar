package engine

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/saenel/ArtexFight/internal/games"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	snapshotFile     = "engine.snapshot"
	snapshotLimit    = 64 << 20
	snapshotMappings = 61000
	snapshotTTL      = 6 * time.Hour
)

// One record per client, regardless of how many identities share its session.
type savedClient struct {
	Game        *games.State            `json:"game,omitempty"`
	Long        map[string]longProgress `json:"long,omitempty"`
	ID          string                  `json:"i"`
	Aliases     []string                `json:"a"`
	Last        time.Time               `json:"l"`
	Memory      MemoryState             `json:"m"`
	Window      time.Time               `json:"w,omitzero"`
	Score       int                     `json:"s,omitempty"`
	Started     bool                    `json:"d,omitempty"`
	Step        int                     `json:"p,omitempty"`
	Writes      int                     `json:"n,omitempty"`
	Theme       string                  `json:"t,omitempty"`
	Affinity    string                  `json:"f,omitempty"`
	Interest    map[string]int          `json:"h,omitempty"`
	FP          string                  `json:"u,omitempty"`
	FirstSignal time.Time               `json:"g,omitzero"`
	FirstRoutes []string                `json:"r,omitempty"`
	Evidence    []string                `json:"e,omitempty"`
}

type snapshotRef struct {
	alias string
	c     *client
	last  time.Time
}

func (e *Engine) snapshotRefs() []snapshotRef {
	e.mu.Lock()
	defer e.mu.Unlock()
	refs := make([]snapshotRef, 0, min(len(e.clients), snapshotMappings))
	for k, c := range e.clients {
		refs = append(refs, snapshotRef{k, c, c.last})
		if len(refs) == snapshotMappings {
			break
		}
	}
	return refs
}

func (c *client) snapshot(last time.Time, aliases []string, now time.Time) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := savedClient{ID: c.id, Aliases: aliases, Last: last, Memory: c.Memory}
	r.Long = c.long
	r.Game = c.game
	if now.Sub(last) <= 15*time.Minute {
		r.Window, r.Score, r.Started = c.window, c.score, c.started
		r.Step, r.Writes, r.Theme = c.step, c.writes, c.theme
		r.Affinity, r.Interest, r.FP = c.affinity, c.interest, c.fp
		r.FirstSignal, r.FirstRoutes = c.firstSignal, c.firstRoutes
		r.Evidence = c.evidence
	}
	// Marshal under the client lock because Memory may contain maps or slices.
	return json.Marshal(r)
}

// Save atomically replaces the private snapshot in dir (normally "data").
func (e *Engine) Save(dir string) error {
	if len(e.Key) == 0 {
		return errors.New("engine snapshot: missing deployment key")
	}
	refs := e.snapshotRefs()
	now := time.Now()
	aliases := make(map[*client][]string)
	for _, ref := range refs {
		if age := now.Sub(ref.last); age >= 0 && age <= snapshotTTL {
			aliases[ref.c] = append(aliases[ref.c], ref.alias)
		}
	}
	var body bytes.Buffer
	for _, ref := range refs {
		keys := aliases[ref.c]
		if len(keys) == 0 {
			continue
		}
		delete(aliases, ref.c)
		line, err := ref.c.snapshot(ref.last, keys, now)
		if err != nil {
			return err
		}
		if body.Len()+len(line)+1+sha256.Size > snapshotLimit {
			return errors.New("engine snapshot too large")
		}
		body.Write(line)
		body.WriteByte('\n')
	}
	tag := snapshotTag(e.Key, body.Bytes())
	body.Write(tag)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".engine-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = body.WriteTo(f); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, snapshotFile))
}

func snapshotTag(key, body []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("engine.snapshot.v1\x00"))
	mac.Write(body)
	return mac.Sum(nil)
}

// Restore is called at startup. Authenticate before decoding and publish only
// after the entire snapshot has been validated.
func (e *Engine) Restore(dir string) error {
	f, err := os.Open(filepath.Join(dir, snapshotFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, snapshotLimit+1))
	if err != nil {
		return err
	}
	n := len(data) - sha256.Size
	if len(e.Key) == 0 || n < 0 || len(data) > snapshotLimit || !hmac.Equal(snapshotTag(e.Key, data[:n]), data[n:]) {
		return errors.New("invalid engine snapshot")
	}
	now := time.Now()
	clients := make(map[string]*client)
	count := 0
	for line := range bytes.Lines(data[:n]) {
		var r savedClient
		if err := json.Unmarshal(line, &r); err != nil {
			return err
		}
		count += len(r.Aliases)
		if count > snapshotMappings || len(r.Aliases) == 0 || r.ID == "" {
			return errors.New("invalid engine snapshot mappings")
		}
		age := now.Sub(r.Last)
		if age < 0 || age > snapshotTTL {
			continue
		}
		c := &client{id: r.ID, last: r.Last, active: r.Last, Memory: r.Memory}
		c.long = r.Long
		c.game = r.Game
		if age <= 15*time.Minute {
			c.window, c.score, c.started = r.Window, r.Score, r.Started
			c.step, c.writes, c.theme = r.Step, r.Writes, r.Theme
			c.affinity, c.interest, c.fp = r.Affinity, r.Interest, r.FP
			c.firstSignal, c.firstRoutes = r.FirstSignal, r.FirstRoutes
			c.evidence = r.Evidence
			c.seen, c.auth, c.recon = map[string]bool{}, map[string]bool{}, map[string]bool{}
		}
		for _, alias := range r.Aliases {
			clients[alias] = c
		}
	}
	e.mu.Lock()
	e.clients = clients
	e.mu.Unlock()
	return nil
}
