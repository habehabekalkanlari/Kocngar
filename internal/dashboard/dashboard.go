package dashboard

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"

	"github.com/saenel/ArtexFight/internal/decoy"
	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/report"
)

func New(l *report.Log, key []byte, settings any, related ...func(string) any) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if (host != "localhost" && !net.ParseIP(host).IsLoopback()) || r.Method != "GET" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("id")
		switch r.URL.Path {
		case "/related":
			if len(related) == 0 || len(id) != 24 {
				http.NotFound(w, r)
				return
			}
			json.NewEncoder(w).Encode(related[0](id))
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(ui))
		case "/settings":
			if current, ok := settings.(func() any); ok {
				json.NewEncoder(w).Encode(current())
				return
			}
			json.NewEncoder(w).Encode(settings)
		case "/weekly", "/timeline", "/report", "/replay":
			s, events := l.Read(id)
			switch r.URL.Path {
			case "/weekly":
				json.NewEncoder(w).Encode(struct {
					report.Summary
					Overview report.Overview
				}{s, s.Overview()})
			case "/timeline":
				json.NewEncoder(w).Encode(events)
			case "/report":
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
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
<b>ARTEX / FIGHT</b> &nbsp; <small>LOCAL · LAST 7 DAYS</small><h1 id=total>Loading…</h1><p id=overview></p><a href=/report>Weekly report</a> · <a href=/settings>Settings</a> · <a href=/manage>Temporary exceptions</a><pre id=signals></pre>
<p id="runtime"></p><p><span id="brain"></span> <button hidden id="disable">Disable LLM</button></p>
<small>Counts cover listed campaigns, including requests before the first diversion. Origin counts routing decisions. Wait adds up across requests. Alert acknowledgments come from transports and do not confirm human receipt.</small><main></main>
<script>
const total=document.querySelector('#total'),overview=document.querySelector('#overview'),signals=document.querySelector('#signals')
const brain=document.querySelector('#brain'),disable=document.querySelector('#disable')
async function budget(){
 const s=await (await fetch('/llm')).json()
 brain.textContent='Optional LLM: '+s.State+' '+s.Provider+' '+s.Model+' · '+s.Calls+' calls today · $'+s.SpendUSD.toFixed(4)+' / $'+s.DailyBudgetUSD+' budget'
 disable.hidden=!s.Enabled||!s.CanDisable
}
disable.onclick=async()=>{const res=await fetch('/llm/disable',{method:'POST'});if(!res.ok)brain.textContent=await res.text();else await budget()}
function diversion(t){
 if(!t.Requests)return 'No observed requests'
 const p=100*t.Diverted/t.Requests
 const pct=p>0&&p<0.1?'<0.1%':p<100&&p>99.9?'>99.9%':Number(p.toFixed(1))+'%'
 return t.Diverted+' of '+t.Requests+' observed requests diverted ('+pct+')'
}
function duration(ms){
 if(ms<1000)return ms+' ms'
 if(ms<60000)return Number((ms/1000).toFixed(3))+' s'
 return Math.floor(ms/60000)+' min '+Math.floor(ms%60000/1000)+' s'
}
function details(t){
 return 'Sent to origin: '+t.Origin+' ('+t.AfterDetection+' after detection) · Canary hits: '+t.Canaries+' · Shadow writes: '+t.ShadowWrites+' · Combined wait: '+duration(t.WaitMS)
}
async function refresh(){
budget().catch(()=>brain.textContent='Budget status unavailable')
const cfg=await (await fetch('/settings')).json()
const cap=cfg.tarpit
document.querySelector('#runtime').textContent=cfg.mode+' · '+(cfg.profile||'general')+' · Delays '+cap.occupied+'/'+cap.capacity+' · Shed '+cap.shed+' · Overflow requests '+cfg.overflow+' · Edge '+JSON.stringify(cfg.edge)+' · Local baseline '+JSON.stringify(cfg.baseline)
const res=await fetch('/weekly')
if(!res.ok)throw Error()
const s=await res.json()
total.textContent=diversion(s.Overview)
overview.textContent='Campaigns: '+Object.keys(s.Campaigns).length+' · '+details(s.Overview)+' ('+Number((s.WaitMS/3600000).toPrecision(4))+' request-hours)'
signals.textContent='Dropped records or alerts since startup: '+s.Dropped+'\nSignals: '+(Object.entries(s.Signals).sort((a,b)=>b[1]-a[1]).slice(0,5).map(([k,v])=>k+' '+v).join(' · ')||'none')
const m=document.querySelector('main');m.replaceChildren()
for(const [id,t] of Object.entries(s.Campaigns).sort((a,b)=>Date.parse(b[1].Last)-Date.parse(a[1].Last))){
const a=document.createElement('article')
const line=(tag,text)=>{const el=document.createElement(tag);el.textContent=text;a.append(el)}
line('b',id+' · peak risk '+t.Score)
if(t.Evidence)line('p','Recent risk evidence: '+t.Evidence.join(' · '))
if(t.Cluster)line('p','Similar workflow group: '+t.Cluster+' (not identity)')
line('h2',diversion(t))
line('p',details(t))
if(t.FirstSignalToAlertAckMS!=null)line('p','First signal to alert transport acknowledgment: '+duration(t.FirstSignalToAlertAckMS))
else if(t.AlertsConfigured)line('p','No alert transport acknowledgment recorded.')
for(const p of ['report','timeline','related']){const link=document.createElement('a');link.href='/'+p+'?id='+encodeURIComponent(id);link.textContent=p+' ';a.append(link)}m.append(a)}
if(!m.children.length)m.textContent='No campaigns recorded.'
}async function update(){
try{if(!document.hidden)await refresh()}catch{total.textContent='Dashboard offline · data may be stale'}
setTimeout(update,10000)
}update()</script>`
