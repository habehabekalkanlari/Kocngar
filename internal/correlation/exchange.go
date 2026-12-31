package correlation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	maxPeers   = 16
	maxEntries = 64
	maxFile    = 64 << 10
	maxAge     = 2 * time.Minute
	prefix     = "artex-v1-"
)

var nodeName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

type record struct {
	ID     string
	Issuer string `json:",omitempty"`
	Until  int64
	Routes [5]byte
	Rare   uint16
}

type snapshot struct {
	Created int64
	Records []record
}

type peerCampaign struct {
	node string
	campaign
}

type remoteLink struct {
	Node string `json:"node"`
	link
}

func (g *Graph) snapshot() snapshot {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	s := snapshot{Created: now.UnixMilli()}
	for i := range g.nodes {
		c := &g.nodes[i]
		if c.until.After(maxTime(now, g.latest)) && !c.until.After(now.Add(ttl)) {
			s.Records = append(s.Records, record{c.id, c.issuer, c.until.UnixMilli(), c.routes, c.rare})
		}
	}
	return s
}

func signature(secret, node string, data []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	io.WriteString(mac, prefix+node+"\x00")
	mac.Write(data)
	return mac.Sum(nil)
}

func publish(dir, node, secret string, s snapshot) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	data = append(signature(secret, node, data), data...)
	if len(data) > maxFile {
		return errors.New("correlation snapshot too large")
	}
	f, err := os.CreateTemp(dir, ".artex-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, prefix+node))
}

func readPeer(path, node, secret string, now time.Time) []peerCampaign {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil
	}
	buf, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(buf) <= sha256.Size || len(buf) > maxFile {
		return nil
	}
	data := buf[sha256.Size:]
	if !hmac.Equal(buf[:sha256.Size], signature(secret, node, data)) {
		return nil
	}
	var s snapshot
	if json.Unmarshal(data, &s) != nil || len(s.Records) > capacity ||
		s.Created <= now.Add(-maxAge).UnixMilli() || s.Created > now.Add(5*time.Second).UnixMilli() {
		return nil
	}
	created := time.UnixMilli(s.Created)
	deadline := created.Add(maxAge)
	out := make([]peerCampaign, 0, len(s.Records))
	for _, r := range s.Records {
		if !validID(r.ID) || (r.Issuer != "" && (!validID(r.Issuer) || r.Issuer == r.ID)) ||
			r.Until <= now.UnixMilli() || r.Until > created.Add(ttl).UnixMilli() || r.Rare>>len(signals) != 0 {
			continue
		}
		var c campaign
		for _, code := range r.Routes {
			if code != 0 && int(code) <= len(routes) {
				c.visit(routes[code-1])
			}
		}
		if c.routes != r.Routes {
			continue
		}
		c.id, c.issuer, c.rare = r.ID, r.Issuer, r.Rare
		c.until = time.UnixMilli(r.Until)
		if deadline.Before(c.until) {
			c.until = deadline
		}
		out = append(out, peerCampaign{node, c})
	}
	return out
}

// Exchange publishes local evidence and replaces the advisory peer snapshot.
// Only exchanges serialize on disk I/O; observations never wait for the disk.
func (g *Graph) Exchange(dir, node, secret string) error {
	g.exchangeMu.Lock()
	defer g.exchangeMu.Unlock()
	var peers []peerCampaign
	defer func() {
		g.mu.Lock()
		g.peers = peers
		g.mu.Unlock()
	}()
	if dir == "" || !nodeName.MatchString(node) || len(secret) < 32 {
		return errors.New("invalid correlation directory, node or key")
	}
	if err := publish(dir, node, secret, g.snapshot()); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	names, err := d.Readdirnames(maxEntries)
	if err != nil && err != io.EOF {
		return err
	}
	sort.Strings(names)
	now := time.Now()
	count := 0
	for _, name := range names {
		peer, ok := strings.CutPrefix(name, prefix)
		if !ok || peer == node || !nodeName.MatchString(peer) {
			continue
		}
		peers = append(peers, readPeer(filepath.Join(dir, name), peer, secret, now)...)
		count++
		if count == maxPeers {
			break
		}
	}
	return nil
}

// Remote compares local evidence with fresh peer sketches only.
func (g *Graph) Remote(id string) any {
	out := []remoteLink{}
	if !validID(id) {
		return out
	}
	g.mu.Lock()
	i, ok := g.index[id]
	local, peers, now := g.nodes[i], g.peers, maxTime(time.Now(), g.latest)
	g.mu.Unlock()
	if !ok || !local.until.After(now) {
		return out
	}
	for i := range peers {
		p := &peers[i]
		if p.id == id || !p.until.After(now) {
			continue
		}
		if l := compare(&local, &p.campaign); len(l.Reasons) >= 2 {
			out = append(out, remoteLink{p.node, l})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.Reasons) != len(b.Reasons) {
			return len(a.Reasons) > len(b.Reasons)
		}
		if a.Node != b.Node {
			return a.Node < b.Node
		}
		return a.ID < b.ID
	})
	return out[:min(16, len(out))]
}
