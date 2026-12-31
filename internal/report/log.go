package report

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/saenel/ArtexFight/internal/decoy"
	"io"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type Event struct {
	decoy.View
	At               time.Time
	Method, PathHash string
	BodyHash         string `json:",omitempty"`
	Status           int
	WaitMS           int64
}
type Alerts struct{ Webhook, Email, Telegram string }
type Log struct {
	done                  chan struct{}
	Dir                   string
	Queue, urgent, normal chan Event
	Dropped               atomic.Uint64
	alerts                Alerts
}

func Open(dir string, a Alerts) *Log {
	l := &Log{Dir: dir, Queue: make(chan Event, 8192), urgent: make(chan Event, 128), normal: make(chan Event, 128), alerts: a}
	l.done = make(chan struct{})
	go l.write()
	if a != (Alerts{}) {
		go l.notify(l.urgent)
		go l.notify(l.normal)
	}
	return l
}

// Close waits for queued disk writes after the last request has finished.
func (l *Log) Close() { close(l.Queue); <-l.done }
func (l *Log) Add(e Event) {
	select {
	case l.Queue <- e:
	default:
		l.Dropped.Add(1)
	}
}
func (l *Log) write() {
	defer close(l.done)
	defer close(l.normal)
	defer close(l.urgent)
	var file *os.File
	var date string
	for e := range l.Queue {
		day := e.At.UTC().Format(time.DateOnly)
		if date != day || file == nil {
			if file != nil {
				file.Close()
			}
			date = day
			var err error
			file, err = os.OpenFile(filepath.Join(l.Dir, day+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				l.Dropped.Add(1)
				continue
			}
			names, _ := filepath.Glob(filepath.Join(l.Dir, "*.jsonl"))
			for _, n := range names {
				t, err := time.Parse(time.DateOnly, strings.TrimSuffix(filepath.Base(n), ".jsonl"))
				if err == nil && time.Since(t) > 8*24*time.Hour {
					os.Remove(n)
				}
			}
		}
		if json.NewEncoder(file).Encode(e) != nil {
			l.Dropped.Add(1)
		}
		if l.alerts != (Alerts{}) && (e.Start || e.Source != "") {
			q := l.normal
			if e.Source != "" {
				q = l.urgent
			}
			select {
			case q <- e:
			default:
				l.Dropped.Add(1)
			}
		}
	}
	if file != nil {
		file.Close()
	}
}
func (l *Log) notify(q chan Event) {
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(url string, data []byte) {
		res, err := client.Post(url, "application/json", bytes.NewReader(data))
		if err != nil {
			log.Print("alert transport failed")
			return
		}
		res.Body.Close()
		if res.StatusCode >= 300 {
			log.Print("alert rejected")
		}
	}
	for e := range q {
		data, _ := json.Marshal(struct {
			ID, State, Source    string
			Score                int
			Signals, FirstRoutes []string
			SignalToQueueMS      int64
		}{e.ID, e.State, e.Source, e.Score, e.Signals, e.FirstRoutes, e.SignalAgeMS + time.Since(e.At).Milliseconds()})
		a := l.alerts
		if a.Webhook != "" {
			post(a.Webhook, data)
		}
		if a.Telegram != "" {
			b, _ := json.Marshal(map[string]string{"chat_id": a.Telegram, "text": string(data)})
			post("https://api.telegram.org/bot"+os.Getenv("TELEGRAM_BOT_TOKEN")+"/sendMessage", b)
		}
		if a.Email != "" {
			if mail(a.Email, data) != nil {
				log.Print("mail relay failed")
			}
		}
	}
}

func mail(to string, data []byte) error {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:25", 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, "localhost")
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.Mail("alerts@localhost"); err != nil {
		return err
	}
	if err = c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "Subject: ArtexFight incident\r\n\r\n%s\r\n", data); err != nil {
		return err
	}
	return w.Close()
}

type Totals struct {
	FirstSignalToDiversionMS                             int64
	Requests, Diverted, Origin, Canaries, AfterDetection int
	WaitMS                                               int64
	Score                                                int
	Last                                                 time.Time
}
type Summary struct {
	Campaigns map[string]*Totals
	Signals   map[string]int
	WaitMS    int64
	Dropped   uint64
}

func (l *Log) Read(id string) (Summary, []Event) {
	s := Summary{map[string]*Totals{}, map[string]int{}, 0, l.Dropped.Load()}
	events := []Event{}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for i := 7; i >= 0; i-- {
		f, err := os.Open(filepath.Join(l.Dir, time.Now().UTC().AddDate(0, 0, -i).Format(time.DateOnly)+".jsonl"))
		if err != nil {
			continue
		}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			var e Event
			if json.Unmarshal(scan.Bytes(), &e) != nil || e.At.Before(cutoff) || id != "" && e.ID != id {
				continue
			}
			if id != "" {
				events = append(events, e)
			}
			t := s.Campaigns[e.ID]
			if t == nil {
				t = &Totals{}
				s.Campaigns[e.ID] = t
			}
			t.Requests++
			if e.Start {
				t.FirstSignalToDiversionMS = e.SignalAgeMS
			}
			t.Score = max(t.Score, e.Score)
			t.Last = e.At
			if e.Step > 0 {
				t.Diverted++
				t.WaitMS += e.WaitMS
				s.WaitMS += e.WaitMS
			} else if e.State == "observe" {
				t.Origin++
				if t.Diverted > 0 {
					t.AfterDetection++
				}
			}
			if e.Source != "" {
				t.Canaries++
			}
			for _, sig := range e.Signals {
				s.Signals[sig]++
			}
		}
		if err := scan.Err(); err != nil {
			log.Print("timeline read incomplete: ", err)
		}
		f.Close()
	}
	for k, t := range s.Campaigns {
		if t.Diverted == 0 && t.Canaries == 0 {
			delete(s.Campaigns, k)
		}
	}
	return s, events
}
func Describe(w io.Writer, s Summary, events []Event) {
	fmt.Fprintf(w, "ArtexFight | last 7 days | %.3f cumulative request-hours delayed\nSignals: %v\n", float64(s.WaitMS)/3600000, s.Signals)
	for id, t := range s.Campaigns {
		fmt.Fprintf(w, "%s: %d/%d diverted (%.1f%%), %d origin (%d after detection), %d canaries, %.2fs delayed\n", id, t.Diverted, t.Requests, 100*float64(t.Diverted)/float64(t.Requests), t.Origin, t.AfterDetection, t.Canaries, float64(t.WaitMS)/1000)
	}
	for _, e := range events {
		fmt.Fprintf(w, "%s %s %s %d %s score=%d signals=%v source=%s\n", e.At.Format(time.RFC3339), e.Method, e.Route, e.Status, e.State, e.Score, e.Signals, e.Source)
	}
}
