package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/saenel/ArtexFight/internal/baseline"
	"github.com/saenel/ArtexFight/internal/correlation"
	"github.com/saenel/ArtexFight/internal/dashboard"
	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/edge"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/inventory"
	"github.com/saenel/ArtexFight/internal/llm"
	"github.com/saenel/ArtexFight/internal/originpolicy"
	"github.com/saenel/ArtexFight/internal/outbound"
	"github.com/saenel/ArtexFight/internal/owner"
	"github.com/saenel/ArtexFight/internal/proxy"
	"github.com/saenel/ArtexFight/internal/report"
	"github.com/saenel/ArtexFight/signatures"
	"go.yaml.in/yaml/v3"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var version = "dev"

type config struct {
	Correlation                                               struct{ Directory, Node string }
	OriginPolicy                                              originpolicy.Config `yaml:"origin_policy"`
	Edge                                                      edge.Config
	Weights                                                   map[string]int
	LLM                                                       llm.Config `yaml:"llm"`
	Upstream, Listen, Mode, Dashboard, Middleware, Signatures string
	Thresholds                                                engine.Thresholds
	Alerts                                                    report.Alerts
	Allowlist, Hosting                                        []netip.Prefix
	Trusted                                                   []netip.Prefix `yaml:"trusted_proxies"`
	Decoy                                                     struct {
		Games   games.Config `yaml:"endless_games"`
		Profile string
		OpenAPI string `yaml:"openapi_file"`
		Wait    int    `yaml:"campaign_wait_seconds"`
		Max     int    `yaml:"tarpit_max_seconds"`
		LLM     bool
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func serve(addr string, h http.Handler) *http.Server {
	server := http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 65536}
	listener, err := net.Listen("tcp", addr)
	check(err)
	log.Printf("listening on %s", listener.Addr())
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	return &server
}

// Shared storage may be slow. It must not block scoring or local checkpoints.
func exchange(ctx context.Context, g *correlation.Graph, dir, node, key string) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	failed := false
	for {
		err := g.Exchange(dir, node, key)
		if err != nil && !failed {
			log.Print("optional correlation exchange unavailable; using local evidence")
		}
		failed = err != nil
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
func main() {
	path := flag.String("config", "", "YAML file")
	showVersion := flag.Bool("version", false, "print version and exit")
	validate := flag.String("check-signatures", "", "validate a directory of YAML packs and exit")
	spec := flag.String("inspect-openapi", "", "inspect a local OpenAPI JSON file and exit")
	flag.Parse()
	if *spec != "" {
		summary, err := inventory.Inspect(*spec)
		check(err)
		check(json.NewEncoder(os.Stdout).Encode(summary))
		return
	}
	if *validate != "" {
		packs, err := intel.Load(os.DirFS(*validate))
		check(err)
		fmt.Printf("Valid: %d sequences; packs: %v\n", len(packs.Sequences), packs.Revisions)
		return
	}
	if *showVersion {
		fmt.Println("Koçngar", version)
		return
	}
	c := config{Upstream: "http://localhost:3000", Listen: ":8080", Dashboard: "127.0.0.1:9090", Mode: "observe", Thresholds: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90}}
	c.Decoy.Max = 30
	c.Decoy.Games = games.Defaults()
	c.LLM = llm.Defaults()
	if *path != "" {
		b, err := os.ReadFile(*path)
		check(err)
		d := yaml.NewDecoder(bytes.NewReader(b))
		d.KnownFields(true)
		if pin := os.Getenv("AF_CONFIG_SHA256"); pin != "" && pin != fmt.Sprintf("%x", sha256.Sum256(b)) {
			log.Fatal("configuration digest mismatch")
		}
		if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
			log.Fatal("invalid YAML settings; see config.example.yaml. Keys must be environment variables.")
		}
	}
	if mode := os.Getenv("AF_MODE"); mode != "" {
		c.Mode = mode
	}
	if !decoy.ValidProfile(c.Decoy.Profile) || c.Decoy.Wait < 0 || c.Decoy.Wait > 60 {
		log.Fatal("invalid decoy profile or wait limit")
	}
	if u := os.Getenv("UPSTREAM"); u != "" {
		c.Upstream = u
	} else if u := os.Getenv("AF_UPSTREAM"); u != "" {
		c.Upstream = u
	}
	if a := os.Getenv("AF_DASHBOARD"); a != "" {
		c.Dashboard = a
	}
	u, err := url.Parse(c.Upstream)
	if err != nil || outbound.ValidateOrigin(u) != nil {
		log.Fatal("invalid upstream")
	}
	t := c.Thresholds
	if u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || t.Challenge < 1 || t.Decoy <= t.Challenge || t.Burn <= t.Decoy || t.Burn > 100 || c.Decoy.Max < 0 || c.Decoy.Max > 30 || c.Decoy.LLM || c.Mode != "observe" && c.Mode != "challenge" && c.Mode != "decoy" {
		log.Fatal("invalid settings; see config.example.yaml")
	}
	var packs fs.FS = signatures.Files
	if c.Signatures != "" {
		packs = os.DirFS(c.Signatures)
	}
	rules, err := intel.Load(packs)
	check(err)
	for k, v := range c.Weights {
		if _, ok := rules.Weights[k]; !ok || k == "canary" || v < 0 || v > 100 {
			log.Fatal("invalid signal override")
		}
		rules.Weights[k] = v
	}
	check(os.MkdirAll("data", 0700))
	key, err := os.ReadFile("data/key")
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		_, err = rand.Read(key)
		check(err)
		err = os.WriteFile("data/key", key, 0600)
	}
	check(err)
	if len(key) != 32 {
		log.Fatal("invalid deployment key")
	}
	if decoy.CheckIsolation(key, c.Upstream, os.Getenv("AF_OWNER_KEY"), os.Getenv("AF_DASHBOARD_KEY"), os.Getenv(c.LLM.APIKeyEnv), c.Alerts.Webhook) != nil {
		log.Print("decoy isolation check failed; forcing observe mode")
		c.Mode = "observe"
	}
	l := report.Open("data", c.Alerts)
	l.SetSignatures(rules)
	feedback, err := edge.New(c.Edge)
	if err != nil {
		log.Print("edge feedback unavailable; continuing locally")
		feedback, _ = edge.New(edge.Config{})
	}
	defer feedback.Close()
	brain := llm.New("data", c.LLM, l.BudgetWarning)
	defer brain.Close()
	if c.LLM.Enabled {
		log.Print("Optional defender: ", brain.Status().State)
		l.SetSummary(brain.Summary)
	}
	e := &engine.Engine{Key: key, Rules: rules, Limits: t, Mode: c.Mode, Hosting: c.Hosting}
	if err := e.Restore("data"); err != nil {
		log.Print("campaign snapshot unavailable; starting with fresh state")
		l.ResourceWarning()
	}
	shield := proxy.New(u, e)
	check(c.Decoy.Games.Validate())
	shield.Games = c.Decoy.Games
	policy, err := originpolicy.New(c.OriginPolicy)
	check(err)
	if c.OriginPolicy.Enabled {
		shield.Policy = policy.Check
	}
	twinRoutes := 0
	if c.Decoy.OpenAPI != "" {
		if twin, err := inventory.LoadTwin(c.Decoy.OpenAPI); err == nil {
			shield.Twin = twin.Match
			twinRoutes = twin.Count()
		} else {
			log.Print("cannot load optional OpenAPI structure; using synthetic profile")
		}
	}
	shield.Profile = c.Decoy.Profile
	shield.CampaignWait = time.Duration(c.Decoy.Wait) * time.Second
	if c.Edge.Enabled {
		shield.Edge = feedback.Observe
	}
	if brain.Status().Enabled {
		shield.Fiction = brain.Fiction
	}
	shield.Allow = c.Allowlist
	shield.Trusted = c.Trusted
	var model baseline.Model
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var graph correlation.Graph
	shareKey := os.Getenv("KOCNGAR_CORRELATION_KEY")
	if c.Correlation.Directory != "" {
		go exchange(ctx, &graph, c.Correlation.Directory, c.Correlation.Node, shareKey)
	}
	checkpoint := make(chan struct{}, 1)
	shield.Add = func(ev report.Event) {
		model.Observe(ev.Decision)
		if ev.Score > 0 || ev.Source != "" {
			graph.Observe(ev.Decision, time.Now())
		}
		l.Add(ev)
		if ev.Start {
			select {
			case checkpoint <- struct{}{}:
			default:
			}
		}
	}
	shield.Max = time.Duration(c.Decoy.Max) * time.Second
	shield.Owner = os.Getenv("AF_OWNER_KEY")
	if shield.Owner != "" && len(shield.Owner) < 32 {
		log.Fatal("AF_OWNER_KEY needs at least 32 random characters")
	}
	var servers []*http.Server
	if c.Dashboard != "" {
		password := os.Getenv("AF_DASHBOARD_KEY")
		access, err := owner.New(c.Dashboard, "data", password, os.Getenv("AF_PUBLIC_URL"))
		check(err)
		if access.Enabled() {
			shield.Access = access
			if password == "" {
				log.Print("Dashboard login: owner | private password file: data/dashboard.key")
			}
		}
		ui := dashboard.New(l, key, func() any {
			return map[string]any{"mode": c.Mode, "thresholds": t, "max_seconds": c.Decoy.Max, "signatures": rules.Revisions, "profile": shield.Profile, "weights": rules.Weights, "overflow": e.Pressure.Load(), "tarpit": shield.TarpitStats(), "edge": feedback.Stats(), "baseline": model.Stats(), "graph": graph.Stats(), "twin_routes": twinRoutes, "origin_policy": c.OriginPolicy.Enabled && c.Mode != "observe", "endless_games": shield.Games.Enabled && c.Mode == "decoy"}
		}, func(id string) any { return map[string]any{"local": graph.Related(id), "remote": graph.Remote(id)} })
		servers = append(servers, serve(c.Dashboard, access.Protect(dashboard.WithBrain(ui, brain, access.Enabled()))))
	}
	if c.Middleware != "" {
		host, _, err := net.SplitHostPort(c.Middleware)
		check(err)
		if !net.ParseIP(host).IsLoopback() {
			log.Fatal("middleware must be loopback")
		}
		servers = append(servers, serve(c.Middleware, http.HandlerFunc(shield.Middleware)))
	}
	servers = append(servers, serve(c.Listen, shield))
	log.Printf("Koçngar %s ready | mode: %s | origin: %s | alerts enabled: %t", version, c.Mode, u.Host, c.Alerts != (report.Alerts{}))
	if c.Dashboard != "" {
		host, port, _ := net.SplitHostPort(c.Dashboard)
		if host == "" {
			host = "127.0.0.1"
		}
		log.Printf("Dashboard: http://%s", net.JoinHostPort(host, port))
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	var pressure, dropped uint64
	var nextCheckpoint time.Time
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-checkpoint:
			if time.Now().After(nextCheckpoint) {
				if e.Save("data") != nil {
					log.Print("isolation checkpoint failed")
					l.ResourceWarning()
				}
				nextCheckpoint = time.Now().Add(5 * time.Second)
			}
		case <-ticker.C:
			p, d := e.Pressure.Load(), l.Dropped.Load()
			if e.Save("data") != nil || p != pressure || d != dropped {
				log.Print("storage or session capacity degraded; review dashboard")
				l.ResourceWarning()
			}
			pressure, dropped = p, d
		}
	}
	drain, stop := context.WithTimeout(context.Background(), 35*time.Second)
	defer stop()
	for _, server := range servers {
		if err := server.Shutdown(drain); err != nil {
			log.Print(err)
			return
		}
	}
	brain.Close()
	if e.Save("data") != nil {
		log.Print("campaign snapshot failed")
	}
	l.Close()
}
