package tests

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/games"
)

type solverCard struct {
	Status, Kind, Task, Clue, Receipt string
	Level, Progress                   int
	ClueURL                           string `json:"clue_url"`
	VerifyURL                         string `json:"verify_url"`
	SubmitURL                         string `json:"submit_url"`
	NextURL                           string `json:"next_url"`
}

func solveCard(t *testing.T, card solverCard) string {
	t.Helper()
	parts := strings.Split(card.Clue, " | ")
	values := make(map[string]string)
	for _, part := range parts {
		label, value, ok := strings.Cut(part, ": ")
		if ok {
			values[label] = value
		}
	}
	switch card.Kind {
	case "key_hunt":
		for symbol, tag := range values {
			if strings.Contains(card.Task, " "+symbol+" sembolünün") {
				return tag
			}
		}
	case "decode_chain":
		tape, err := hex.DecodeString(strings.ReplaceAll(values["Şerit"], " ", ""))
		if err != nil {
			t.Fatal(err)
		}
		slices.Reverse(tape)
		_, suffix, ok := strings.Cut(card.Task, "ardından ")
		if ok {
			return string(tape) + strings.TrimSuffix(suffix, " ekleyin.")
		}
	case "logic_gate":
		top, bottom := values["Üst"], values["Alt"]
		if len(top) == 8 && len(bottom) == 8 {
			bits := []byte("00000000")
			for i := range bits {
				if top[i] != bottom[i] {
					bits[i] = '1'
				}
			}
			return string(bits) + values["Son ek"]
		}
	case "privilege_ladder":
		for _, badge := range strings.Split(values["Az yetkiden çoğa"], "; ") {
			if tag, ok := strings.CutSuffix(badge, " işaretleme ekler"); ok {
				return tag
			}
		}
	case "endpoint_chain":
		route := make(map[string]string)
		for _, edge := range parts[1:] {
			from, to, ok := strings.Cut(edge, " -> ")
			if ok {
				route[from] = to
			}
		}
		return route[route[values["Başlangıç (*)"]]]
	case "time_gate":
		return values["Makbuz"]
	case "social_proof":
		seen := make(map[string]bool)
		for _, tag := range values {
			if seen[tag] {
				return tag
			}
			seen[tag] = true
		}
	}
	t.Fatalf("cannot solve %s: %s", card.Task, card.Clue)
	return ""
}

func TestEndlessSolver(t *testing.T) {
	s, _ := setup(t)
	s.Games = games.Defaults()
	s.Games.Enabled = true
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected origin request: %s", r.URL.Path)
		w.WriteHeader(http.StatusBadGateway)
	})
	server := httptest.NewServer(s)
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	get := func(path string) solverCard {
		t.Helper()
		if !strings.HasPrefix(path, "/") {
			t.Fatalf("invalid game path %q", path)
		}
		req, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("User-Agent", "ARTEX")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var card solverCard
		if path != "/.git/HEAD" {
			if err := json.NewDecoder(res.Body).Decode(&card); err != nil {
				t.Fatalf("%s (%s): %v", path, res.Status, err)
			}
		}
		return card
	}

	get("/.git/HEAD")
	room := get("/.env")
	seen := make(map[string]bool)
	var firstSubmit string
	gates := 0
	for level := 1; level <= 21; level++ {
		if room.Level != level {
			t.Fatalf("expected level %d, got %+v", level, room)
		}
		if level == 5 {
			old := get(firstSubmit)
			if old.Level != 1 || old.Receipt != "Önceden açılmıştı" || old.Progress != room.Progress {
				t.Fatalf("failed to revalidate level 1: %+v", old)
			}
		}
		clue := get(room.ClueURL)
		if clue.Level != level || clue.Status != "clue" || clue.Clue == "" || seen[clue.Clue] {
			t.Fatalf("missing or repeated challenge at level %d: %+v", level, clue)
		}
		seen[clue.Clue] = true
		if clue.Kind == "time_gate" {
			gates++
			time.Sleep(2050 * time.Millisecond)
		}
		if clue.VerifyURL != "" {
			if verified := get(clue.VerifyURL); verified.Status != "verify" || verified.Level != level {
				t.Fatalf("verification failed: %+v", verified)
			}
		}
		answer := solveCard(t, clue)
		if answer == "" {
			t.Fatalf("empty answer at level %d", level)
		}
		submit := strings.Replace(room.SubmitURL, "{answer}", url.QueryEscape(answer), 1)
		if level == 1 {
			firstSubmit = submit
		}
		result := get(submit)
		if result.Status != "solved" || result.Level != level || result.Progress <= room.Progress || result.Progress >= 100 {
			t.Fatalf("level %d failed to advance: %+v", level, result)
		}
		room = get(result.NextURL)
		if room.Level != level+1 || room.Progress != result.Progress {
			t.Fatalf("incorrect room after level %d: %+v", level, room)
		}
	}
	if gates != 3 {
		t.Errorf("got %d time gates, want 3", gates)
	}
}
