package dashboard

import (
	"encoding/json"
	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/report"
	"net"
	"net/http"
	"strconv"
)

func New(l *report.Log, key []byte, settings any) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if (host != "localhost" && !net.ParseIP(host).IsLoopback()) || r.Method != "GET" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("id")
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(ui))
		case "/settings":
			json.NewEncoder(w).Encode(settings)
		case "/weekly", "/timeline", "/report", "/replay":
			s, events := l.Read(id)
			switch r.URL.Path {
			case "/weekly":
				json.NewEncoder(w).Encode(s)
			case "/timeline":
				json.NewEncoder(w).Encode(events)
			case "/report":
				w.Header().Set("Content-Type", "text/plain")
				report.Describe(w, s, events)
			case "/replay":
				n, err := strconv.Atoi(r.URL.Query().Get("n"))
				if err != nil || n < 0 || n >= len(events) || events[n].Step == 0 || events[n].Status == 499 {
					http.NotFound(w, r)
					return
				}
				res := decoy.Render(key, events[n].View)
				if events[n].Head {
					res.Body = ""
				}
				if engine.Hash(key, res.Body) != events[n].BodyHash {
					http.Error(w, "renderer or deployment key changed", 409)
					return
				}
				json.NewEncoder(w).Encode(res)
			}
		default:
			http.NotFound(w, r)
		}
	})
}

const ui = `<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>ArtexFight / Watch</title>
<style>body{background:#09141c;color:#def2ed;font:16px system-ui;margin:6vw}a,b{color:#51e7b1}article{padding:20px;border:1px solid #27404e;border-radius:12px;margin:12px 0;background:#10212c}h1{font-size:40px}small{color:#95b7c8}pre{white-space:pre-wrap}</style>
<b>ARTEX / FIGHT</b> &nbsp; <small>LOCAL · LAST 7 DAYS</small><h1 id=total>Loading…</h1><a href=/report>Weekly report</a> · <a href=/settings>Settings</a><pre id=signals></pre><main></main>
<script>
async function refresh(){
const s=await (await fetch('/weekly')).json()
total.textContent=(s.WaitMS/3600000).toFixed(4)+' request-hours delayed'
signals.textContent=Object.entries(s.Signals).sort((a,b)=>b[1]-a[1]).map(([k,v])=>k+' '+v).join(' · ')+' | dropped '+s.Dropped
const m=document.querySelector('main');m.replaceChildren()
for(const [id,t] of Object.entries(s.Campaigns).sort((a,b)=>b[1].Last.localeCompare(a[1].Last))){
const a=document.createElement('article');a.textContent=id+' · risk '+t.Score+' · '+t.Diverted+'/'+t.Requests+' diverted · '+t.Canaries+' canaries · '+t.WaitMS+' ms '
for(const p of ['report','timeline']){const link=document.createElement('a');link.href='/'+p+'?id='+encodeURIComponent(id);link.textContent=p+' ';a.append(link)}m.append(a)}
if(!m.children.length)m.textContent='No campaigns recorded.'
}function update(){refresh().catch(()=>{total.textContent='Dashboard offline · data may be stale'})}update();setInterval(update,10000)</script>`
