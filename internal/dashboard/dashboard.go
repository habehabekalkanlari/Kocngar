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
			http.Error(w, "yasak", 403)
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
					http.Error(w, "oluşturucu veya dağıtım anahtarı değişti", 409)
					return
				}
				json.NewEncoder(w).Encode(res)
			}
		default:
			http.NotFound(w, r)
		}
	})
}

const ui = `<!doctype html><html lang="tr"><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>Koçngar / İzleme</title>
<style>body{background:#09141c;color:#def2ed;font:16px system-ui;margin:6vw}a,b{color:#51e7b1}article{padding:20px;border:1px solid #27404e;border-radius:12px;margin:12px 0;background:#10212c}h1{font-size:40px}small{color:#95b7c8}pre{white-space:pre-wrap}</style>
<b>Koçngar</b> &nbsp; <small>YEREL · SON 7 GÜN</small><h1 id=total>Yükleniyor…</h1><p id=overview></p><a href=/report>Haftalık rapor</a> · <a href=/settings>Ayarlar</a> · <a href=/manage>Geçici istisnalar</a><pre id=signals></pre>
<pre id="games" hidden></pre><p id="runtime"></p><p><span id="brain"></span> <button hidden id="disable">LLM'i devre dışı bırak</button></p>
<small>Sayaçlar listelenen kampanyaları kapsar; ilk saptırmadan önceki istekler de dahildir. Gerçek site, yönlendirme kararlarını sayar. Bekleme, istekler boyunca toplanır. Uyarı onayları aktarımlardan gelir ve insan tarafından alındığını doğrulamaz.</small><main></main>
<script>
const total=document.querySelector('#total'),overview=document.querySelector('#overview'),signals=document.querySelector('#signals')
const brain=document.querySelector('#brain'),disable=document.querySelector('#disable')
async function budget(){
 const s=await (await fetch('/llm')).json()
 brain.textContent='İsteğe bağlı LLM: '+s.State+' '+s.Provider+' '+s.Model+' · bugün '+s.Calls+' çağrı · $'+s.SpendUSD.toFixed(4)+' / $'+s.DailyBudgetUSD+' bütçe'
 disable.hidden=!s.Enabled||!s.CanDisable
}
disable.onclick=async()=>{const res=await fetch('/llm/disable',{method:'POST'});if(!res.ok)brain.textContent=await res.text();else await budget()}
function diversion(t){
 if(!t.Requests)return 'Gözlemlenen istek yok'
 const p=100*t.Diverted/t.Requests
 const pct=p>0&&p<0.1?'<0.1%':p<100&&p>99.9?'>99.9%':Number(p.toFixed(1))+'%'
 return t.Requests+' gözlemlenen istekten '+t.Diverted+' saptırıldı ('+pct+')'
}
function duration(ms){
 if(ms<1000)return ms+' ms'
 if(ms<60000)return Number((ms/1000).toFixed(3))+' s'
 return Math.floor(ms/60000)+' dk '+Math.floor(ms%60000/1000)+' s'
}
function details(t){
 return 'Gerçek siteye gönderilen: '+t.Origin+' (tespitten sonra '+t.AfterDetection+') · Kanarya isabeti: '+t.Canaries+' · Gölge yazma: '+t.ShadowWrites+' · Toplam bekleme: '+duration(t.WaitMS)
}
function gameDetails(g){
 const labels=m=>Object.entries(m||{}).sort().map(([k,n])=>k+' '+n).join(', ')||'yok'
 const row=t=>t.Requests+' istek · '+t.Attempts+' deneme · '+t.Solved+' çözüldü · En yüksek seviye '+t.MaxLevel+
  ' · '+t.StrategyChanges+' araç sınıfı değişimi · '+t.CanaryTouches+' kanarya dokunuşu · '+t.Hints+' ipucu'+
  ' · İlkten sona süre: '+duration(t.SpanMS)+' · Toplam bekleme: '+duration(t.WaitMS)+
  '\nGözlenen araçlar: '+labels(t.Tools)+' · Sonuçlar: '+labels(t.Outcomes)+(t.Stops?' · Bütçe durmaları: '+labels(t.Stops):'')
 return ['Sonsuz Oyunlar: '+row(g),...Object.entries(g.ByKind).sort().map(([kind,t])=>kind+': '+row(t))].join('\n\n')
}
async function refresh(){
budget().catch(()=>brain.textContent='Bütçe durumu kullanılamıyor')
const cfg=await (await fetch('/settings')).json()
const cap=cfg.tarpit
document.querySelector('#runtime').textContent=cfg.mode+' · '+(cfg.profile||'genel')+' · Gecikmeler '+cap.occupied+'/'+cap.capacity+' · Bırakılan '+cap.shed+' · Taşma istekleri '+cfg.overflow+' · Kenar '+JSON.stringify(cfg.edge)+' · Yerel taban '+JSON.stringify(cfg.baseline)
const res=await fetch('/weekly')
if(!res.ok)throw Error()
const s=await res.json()
total.textContent=diversion(s.Overview)
const games=document.querySelector('#games')
games.hidden=!s.Overview.Games&&!cfg.endless_games
games.textContent=s.Overview.Games?gameDetails(s.Overview.Games):'Sonsuz Oyunlar: kayıtlı etkinlik yok.'
overview.textContent='Kampanyalar: '+Object.keys(s.Campaigns).length+' · '+details(s.Overview)+' ('+Number((s.WaitMS/3600000).toPrecision(4))+' istek-saati)'
signals.textContent='Başlangıçtan beri düşürülen kayıt veya uyarı: '+s.Dropped+'\nSinyaller: '+(Object.entries(s.Signals).sort((a,b)=>b[1]-a[1]).slice(0,5).map(([k,v])=>k+' '+v).join(' · ')||'yok')
const m=document.querySelector('main');m.replaceChildren()
for(const [id,t] of Object.entries(s.Campaigns).sort((a,b)=>Date.parse(b[1].Last)-Date.parse(a[1].Last))){
const a=document.createElement('article')
const line=(tag,text)=>{const el=document.createElement(tag);el.textContent=text;a.append(el)}
line('b',id+' · en yüksek risk '+t.Score)
if(t.Evidence)line('p','Son risk kanıtları: '+t.Evidence.join(' · '))
if(t.Cluster)line('p','Benzer iş akışı grubu: '+t.Cluster+' (kimlik değil)')
line('h2',diversion(t))
line('p',details(t))
if(t.Games)line('pre',gameDetails(t.Games))
if(t.FirstSignalToAlertAckMS!=null)line('p','İlk sinyalden uyarı aktarımı onayına: '+duration(t.FirstSignalToAlertAckMS))
else if(t.AlertsConfigured)line('p','Uyarı aktarımı onayı kaydedilmedi.')
const labels={report:'rapor',timeline:'zaman çizelgesi',related:'ilişkili'}
for(const p of Object.keys(labels)){const link=document.createElement('a');link.href='/'+p+'?id='+encodeURIComponent(id);link.textContent=labels[p]+' ';a.append(link)}m.append(a)}
if(!m.children.length)m.textContent='Kayıtlı kampanya yok.'
}async function update(){
try{if(!document.hidden)await refresh()}catch{total.textContent='Pano çevrimdışı · veriler eski olabilir'}
setTimeout(update,10000)
}update()</script>`
