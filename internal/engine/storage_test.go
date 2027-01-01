package engine

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotCleanAndFlagged(t *testing.T) {
	dir := t.TempDir()
	newEngine := func() *Engine {
		e := &Engine{Key: []byte("deployment-key"), Mode: "decoy", Limits: Thresholds{30, 60, 95}}
		e.Rules.Weights = map[string]int{"canary": 80}
		return e
	}
	e := newEngine()
	clean := httptest.NewRequest("GET", "/private-path?secret=query", nil)
	clean.Header.Set("User-Agent", "private-agent")
	a := e.Decide(clean, "")
	flagged := httptest.NewRequest("POST", "/admin", nil)
	b := e.Decide(flagged, "marker")
	if a.State != "observe" || !b.Start {
		t.Fatal(a, b)
	}
	roaming := httptest.NewRequest("POST", "/admin", nil)
	roaming.RemoteAddr = "192.0.2.10:1234"
	roaming.AddCookie(&http.Cookie{Name: "koc_session", Value: b.ID + "." + Hash(e.Key, "session:"+b.ID)})
	e.Decide(roaming, "")
	if err := e.Save(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, snapshotFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-path", "secret=query", "private-agent", "marker"} {
		if bytes.Contains(data, []byte(secret)) {
			t.Fatalf("snapshot contains %q", secret)
		}
	}
	next := newEngine()
	if err := next.Restore(dir); err != nil {
		t.Fatal(err)
	}
	if got := next.Decide(clean, ""); got.ID != a.ID || got.State != "observe" || got.Score != 0 {
		t.Fatal(got)
	}
	roaming.Header.Del("Cookie")
	if got := next.Decide(roaming, ""); got.ID != b.ID || got.Start || got.Step != 3 || got.Writes != 3 || got.Affinity != "admin" || got.Score != b.Score {
		t.Fatal(got)
	}
	if got := next.Decide(flagged, ""); got.Step != 4 || got.ID != b.ID {
		t.Fatal(got)
	}
	if next.clients["id:"+b.ID].step != 4 {
		t.Fatal("session mapping lost")
	}
}

func TestSnapshotIdle(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	memory := MemoryState{UpdatedUnix: now.Add(-time.Hour).Unix(), RiskSeconds: 7200}
	e := Engine{Key: []byte("key"), clients: map[string]*client{
		"id:idle":    {id: "idle", last: now.Add(-time.Hour), Memory: memory, started: true, score: 90, step: 3, writes: 2, theme: "admin"},
		"id:expired": {id: "expired", last: now.Add(-7 * time.Hour), Memory: memory},
	}}
	if err := e.Save(dir); err != nil {
		t.Fatal(err)
	}
	next := Engine{Key: e.Key}
	if err := next.Restore(dir); err != nil {
		t.Fatal(err)
	}
	c := next.clients["id:idle"]
	if len(next.clients) != 1 || c == nil || c.Memory != memory || c.started || c.score != 0 || c.step != 0 || c.writes != 0 || c.theme != "" {
		t.Fatal("incorrect idle state")
	}
}

func TestSnapshotTamper(t *testing.T) {
	dir := t.TempDir()
	e := Engine{Key: []byte("key")}
	e.lookup("original", "")
	if err := e.Save(dir); err != nil {
		t.Fatal(err)
	}
	next := Engine{Key: []byte("different")}
	if err := next.Restore(dir); err == nil {
		t.Fatal("accepted different deployment key")
	}
	path := filepath.Join(dir, snapshotFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("original"), []byte("modified"), 1)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.Restore(dir); err == nil || e.clients["original"] == nil {
		t.Fatal("tampered snapshot accepted or state lost")
	}
}
