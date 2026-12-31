package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"github.com/saenel/ArtexFight/internal/dashboard"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/intel"
	"github.com/saenel/ArtexFight/internal/proxy"
	"github.com/saenel/ArtexFight/internal/report"
	"github.com/saenel/ArtexFight/signatures"
	"go.yaml.in/yaml/v3"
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
	Upstream, Listen, Mode, Dashboard, Middleware, Signatures string
	Thresholds                                                engine.Thresholds
	Alerts                                                    report.Alerts
	Allowlist, Hosting                                        []netip.Prefix
	Trusted                                                   []netip.Prefix `yaml:"trusted_proxies"`
	Decoy                                                     struct {
		Max int `yaml:"tarpit_max_seconds"`
		LLM bool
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
func main() {
	path := flag.String("config", "", "YAML file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("ArtexFight", version)
		return
	}
	c := config{Upstream: "http://localhost:3000", Listen: ":8080", Dashboard: "127.0.0.1:9090", Mode: "decoy", Thresholds: engine.Thresholds{Challenge: 40, Decoy: 70, Burn: 90}}
	c.Decoy.Max = 30
	if *path != "" {
		b, err := os.ReadFile(*path)
		check(err)
		d := yaml.NewDecoder(bytes.NewReader(b))
		d.KnownFields(true)
		check(d.Decode(&c))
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
	check(err)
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
	l := report.Open("data", c.Alerts)
	e := &engine.Engine{Key: key, Rules: rules, Limits: t, Mode: c.Mode, Hosting: c.Hosting}
	shield := proxy.New(u, e)
	shield.Allow = c.Allowlist
	shield.Trusted = c.Trusted
	shield.Add = l.Add
	shield.Max = time.Duration(c.Decoy.Max) * time.Second
	shield.Owner = os.Getenv("AF_OWNER_KEY")
	if shield.Owner != "" && len(shield.Owner) < 32 {
		log.Fatal("AF_OWNER_KEY needs at least 32 random characters")
	}
	var servers []*http.Server
	if c.Dashboard != "" {
		servers = append(servers, serve(c.Dashboard, dashboard.New(l, key, map[string]any{"mode": c.Mode, "thresholds": t, "max_seconds": c.Decoy.Max})))
	}
	if c.Middleware != "" {
		host, _, err := net.SplitHostPort(c.Middleware)
		check(err)
		if !net.ParseIP(host).IsLoopback() {
			log.Fatal("middleware must be loopback")
		}
		servers = append(servers, serve(c.Middleware, http.HandlerFunc(shield.Middleware)))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	servers = append(servers, serve(c.Listen, shield))
	log.Printf("ArtexFight %s ready | mode: %s | origin: %s | alerts enabled: %t", version, c.Mode, u.Host, c.Alerts != (report.Alerts{}))
	if c.Dashboard != "" {
		host, port, _ := net.SplitHostPort(c.Dashboard)
		if host == "" {
			host = "127.0.0.1"
		}
		log.Printf("Read-only dashboard: http://%s", net.JoinHostPort(host, port))
	}
	<-ctx.Done()
	drain, stop := context.WithTimeout(context.Background(), 35*time.Second)
	defer stop()
	for _, server := range servers {
		if err := server.Shutdown(drain); err != nil {
			log.Print(err)
			return
		}
	}
	l.Close()
}
