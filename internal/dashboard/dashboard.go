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
<style>
:root{color-scheme:dark}
*{box-sizing:border-box}
body{background:#09141c;color:#def2ed;font:16px system-ui,sans-serif;margin:0;padding:24px;line-height:1.45}
.wrap{max-width:1120px;margin:0 auto}
a,b{color:#51e7b1}
header{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px;margin-bottom:18px}
header small{color:#95b7c8}
nav a{text-decoration:none}
nav a:hover{text-decoration:underline}
h2{font-size:18px;margin:0 0 12px}
h3{margin:0;font-size:16px}
.kpis{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px}
.card{padding:16px 18px;border:1px solid #27404e;border-radius:12px;background:#10212c}
.kpi .label{display:block;color:#95b7c8;font-size:13px}
.kpi .value{display:block;font-size:30px;font-weight:700;color:#def2ed;line-height:1.2;margin-top:4px}
.kpi .sub{display:block;color:#95b7c8;font-size:13px;margin-top:2px}
.section{margin-top:14px}
.chips{display:flex;flex-wrap:wrap;gap:8px}
.chip{display:inline-flex;gap:6px;align-items:center;border:1px solid #27404e;border-radius:999px;padding:4px 10px;background:#09141c;font-size:13px}
.chip b{color:#51e7b1}
.muted{color:#95b7c8;font-size:13px}
.campaigns{display:grid;gap:12px}
.campaign{padding:16px 18px;border:1px solid #27404e;border-radius:12px;background:#10212c}
.campaign p{margin:6px 0}
.campaign .meta{display:flex;flex-wrap:wrap;gap:8px 14px;align-items:baseline}
.campaign .phase,.campaign .agent{display:inline-flex;align-items:center;border:1px solid #27404e;border-radius:999px;padding:1px 9px;background:#09141c;color:#51e7b1;font-size:12px}
.campaign .risk{color:#95b7c8;font-size:13px}
.campaign .links{display:flex;flex-wrap:wrap;gap:12px;margin-top:10px;font-size:14px}
details{margin-top:10px}
details summary{cursor:pointer;color:#51e7b1}
.timeline-body,.game-body{margin-top:8px;font-size:13px;color:#95b7c8;max-height:260px;overflow:auto}
.timeline-body div{padding:2px 0;border-bottom:1px solid #27404e}
details pre,.suggestions pre{white-space:pre-wrap;margin:8px 0 0;font:12px/1.45 ui-monospace,SFMono-Regular,Menlo,monospace;color:#95b7c8}
.suggestions{margin-top:12px}
.suggestions h4{margin:0 0 8px;font-size:14px;color:#def2ed}
.suggestions pre{padding:10px;border:1px solid #27404e;border-radius:8px;background:#09141c;overflow:auto}
.coverage-body{margin-top:8px;font-size:13px;color:#95b7c8}
.coverage-body div{padding:3px 0;border-bottom:1px solid #27404e}
footer{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin-top:18px;color:#95b7c8;font-size:12px}
footer button{font:inherit;background:#10212c;color:#def2ed;border:1px solid #27404e;border-radius:6px;padding:2px 6px;cursor:pointer}
[hidden]{display:none}
@media (max-width:600px){body{padding:14px}.kpi .value{font-size:26px}}
</style>
<div class=wrap>
<header>
  <div><b>Koçngar</b> &nbsp; <small>YEREL · SON 7 GÜN</small></div>
  <nav><a href=/report>Haftalık rapor</a> · <a href=/settings>Ayarlar</a> · <a href=/manage>Geçici istisnalar</a></nav>
</header>
<section class=kpis aria-label="Özet göstergeler">
  <article class="card kpi"><span class=label>Saptırılan %</span><span class=value id=kpi-diverted>—</span><span class=sub id=kpi-diverted-sub>yükleniyor…</span></article>
  <article class="card kpi"><span class=label>Kampanya</span><span class=value id=kpi-campaigns>—</span><span class=sub>son 7 gün</span></article>
  <article class="card kpi"><span class=label>Kanarya teması</span><span class=value id=kpi-canaries>—</span><span class=sub>kanarya isabeti</span></article>
  <article class="card kpi"><span class=label>Gölge yazma</span><span class=value id=kpi-shadow>—</span><span class=sub>sahte form yazmaları</span></article>
  <article class="card kpi"><span class=label>Tahmini maliyet</span><span class=value id=kpi-cost>—</span><span class=sub id=kpi-cost-sub>tahmini token —</span></article>
</section>
<section class="card section" aria-labelledby=signals-title>
  <h2 id=signals-title>Sinyaller</h2>
  <div id=signals class=chips><span class="chip muted">yükleniyor…</span></div>
  <p class=muted id=dropped></p>
</section>
<section class=section aria-labelledby=campaigns-title>
  <h2 id=campaigns-title>Kampanyalar</h2>
  <div id=campaigns class=campaigns></div>
</section>
<section class="card section">
  <details><summary>Bu sayılar ne demek?</summary>
  <p class=muted>Maliyet tahmini, saldırganın kendi araçlarıyla harcadığı çabayı kabaca fiyatlandırır: yanıt boyutundan girdi tokenı, istek başına sabit çıktı tokenı ve sabit fiyat varsayımı kullanılır. Gerçek fatura değil, tahmini maliyettir.</p>
  <p class=muted>Sayaçlar listelenen kampanyaları kapsar; ilk saptırmadan önceki istekler de dahildir. Gerçek site, yönlendirme kararlarını sayar. Bekleme, istekler boyunca toplanır. Uyarı onayları aktarımlardan gelir ve insan tarafından alındığını doğrulamaz.</p>
  </details>
</section>
<section class="card section">
  <details id=games hidden><summary>Sonsuz Oyunlar</summary><pre id=games-body></pre></details>
</section>
<section class="card section" aria-labelledby=coverage-title>
  <details id=coverage><summary id=coverage-title>Kapsama</summary><div id=coverage-body class=coverage-body><p class=muted>yükleniyor…</p></div></details>
</section>
<footer><span id=runtime></span><span aria-hidden=true> · </span><span id=brain></span><button hidden id=disable>LLM'i devre dışı bırak</button></footer>
</div>
<template id=timeline-template><details class=timeline><summary>Zaman çizelgesi</summary><div class=timeline-body></div></details></template>
<template id=game-template><details class=game-details><summary>Sonsuz Oyunlar</summary><pre class=game-body></pre></details></template>
<template id=suggestion-template><section class=suggestions><h4>İmza önerileri</h4><div class=suggestion-list></div></section></template>
<script>
const kpiDiverted=document.querySelector('#kpi-diverted'),kpiDivertedSub=document.querySelector('#kpi-diverted-sub')
const kpiCampaigns=document.querySelector('#kpi-campaigns'),kpiCanaries=document.querySelector('#kpi-canaries'),kpiShadow=document.querySelector('#kpi-shadow')
const kpiCost=document.querySelector('#kpi-cost'),kpiCostSub=document.querySelector('#kpi-cost-sub')
const signals=document.querySelector('#signals'),dropped=document.querySelector('#dropped')
const runtime=document.querySelector('#runtime'),brain=document.querySelector('#brain'),disable=document.querySelector('#disable')
const campaigns=document.querySelector('#campaigns'),games=document.querySelector('#games'),gamesBody=document.querySelector('#games-body'),coverageBody=document.querySelector('#coverage-body')
const timelineTemplate=document.querySelector('#timeline-template'),gameTemplate=document.querySelector('#game-template'),suggestionTemplate=document.querySelector('#suggestion-template')
async function budget(){
 const s=await (await fetch('/llm')).json()
 brain.textContent='İsteğe bağlı LLM: '+s.State+' '+s.Provider+' '+s.Model+' · bugün '+s.Calls+' çağrı · $'+s.SpendUSD.toFixed(4)+' / $'+s.DailyBudgetUSD+' bütçe'
 disable.hidden=!s.Enabled||!s.CanDisable
}
disable.onclick=async()=>{const res=await fetch('/llm/disable',{method:'POST'});if(!res.ok)brain.textContent=await res.text();else await budget()}
function percentText(d,total){
 if(!total)return '—'
 const p=100*d/total
 if(p>0&&p<0.1)return '<0.1%'
 if(p<100&&p>99.9)return '>99.9%'
 return Number(p.toFixed(1))+'%'
}
function ratio(t){return t.Diverted+'/'+t.Requests}
function diversion(t){
 if(!t.Requests)return 'Gözlemlenen istek yok'
 return t.Requests+' gözlemlenen istekten '+t.Diverted+' saptırıldı ('+percentText(t.Diverted,t.Requests)+')'
}
function duration(ms){
 if(ms<1000)return ms+' ms'
 if(ms<60000)return Number((ms/1000).toFixed(3))+' s'
 return Math.floor(ms/60000)+' dk '+Math.floor(ms%60000/1000)+' s'
}
function money(usd){
 if(!usd)return '$0.0000'
 if(usd<0.01)return '$'+usd.toFixed(4)
 return '$'+usd.toFixed(2)
}
function costText(c){
 if(!c||!c.Interactions)return 'Tahmini maliyet: kayıt yok'
 return 'Tahmini maliyet: '+money(c.USD)+' · tahmini token '+c.Tokens+' (girdi '+c.InputTokens+', çıktı '+c.OutputTokens+') · etkileşim '+c.Interactions+' · süre '+duration(c.SpanMS)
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
function coverageRow(label,value){
 const row=document.createElement('div')
 const b=document.createElement('b');b.textContent=label+': '
 row.append(b,document.createTextNode(value))
 coverageBody.append(row)
}
function renderCoverage(c){
 coverageBody.replaceChildren()
 if(!c||!c.HasData){const p=document.createElement('p');p.className='muted';p.textContent='Henüz veri yok';coverageBody.append(p);return}
 const dead=c.DeadSignatures||[]
 coverageRow('Hiç ateşlenmeyenler',dead.length?dead.join(', '):'yok')
 const top=(c.TopSignatures||[]).map(x=>x.Name+' ('+x.Count+')')
 coverageRow('En çok ateşlenenler',top.length?top.join(', '):'yok')
 const paths=(c.UnmatchedPaths||[]).map(x=>x.Path+' ('+x.Count+')')
 coverageRow('İmzasız yakalananlar',paths.length?paths.join(', '):'yok')
 let detection='yok'
 if(c.DetectionCount){
  detection=duration(c.AverageDetectionMS)
  if(c.SlowestCampaign)detection+=' · En yavaş kampanya: '+c.SlowestCampaign+' ('+duration(c.SlowestDetectionMS)+')'
 }
 coverageRow('Ortalama tespit süresi',detection)
}
function renderSignals(s){
 signals.replaceChildren()
 const top=Object.entries(s.Signals||{}).sort((a,b)=>b[1]-a[1]).slice(0,5)
 if(!top.length){const c=document.createElement('span');c.className='chip muted';c.textContent='yok';signals.append(c)}
 for(const [name,count] of top){
  const c=document.createElement('span');c.className='chip'
  const b=document.createElement('b');b.textContent=name
  c.append(b,' ',String(count))
  signals.append(c)
 }
 dropped.textContent='Başlangıçtan beri düşürülen kayıt veya uyarı: '+s.Dropped
}
function timelineDetails(id){
 const d=timelineTemplate.content.firstElementChild.cloneNode(true)
 const body=d.querySelector('.timeline-body')
 d.addEventListener('toggle',async()=>{
  if(!d.open||d.dataset.loaded)return
  d.dataset.loaded='1'
  body.textContent='Yükleniyor…'
  try{
   const events=await (await fetch('/timeline?id='+encodeURIComponent(id))).json()
   body.replaceChildren()
   if(!events.length){body.textContent='Kayıt yok.';return}
   for(const e of events){
    const row=document.createElement('div')
    const parts=[e.At?new Date(e.At).toLocaleString('tr-TR'):'',e.Method||'',e.Route||'',e.Status?String(e.Status):'',e.State||'',e.Score?'risk '+e.Score:''].filter(Boolean)
    row.textContent=parts.join(' · ')
    body.append(row)
   }
  }catch{body.textContent='Zaman çizelgesi alınamadı.'}
 })
 return d
}
function phaseText(p){
 if(p==='Keşif'||p==='Sömürü'||p==='İçeride')return p
 return 'Keşif'
}
function campaignCard(id,t){
 const a=document.createElement('article');a.className='campaign'
 const meta=document.createElement('div');meta.className='meta'
 const title=document.createElement('h3');title.textContent=id
 const phase=document.createElement('span');phase.className='phase';phase.textContent=phaseText(t.Phase)
 const risk=document.createElement('span');risk.className='risk';risk.textContent='en yüksek risk '+t.Score
 meta.append(title,phase,risk)
 if(t.Agent&&t.AgentScore>=50){
  const agent=document.createElement('span');agent.className='agent';agent.textContent='Muhtemel ajan: '+t.Agent+' (%'+t.AgentScore+')'
  meta.append(agent)
 }
 a.append(meta)
 const line=(tag,text)=>{const el=document.createElement(tag);el.textContent=text;a.append(el);return el}
 line('p',diversion(t))
 line('p',details(t))
 line('p',costText(t.Cost))
 if(t.Evidence)line('p','Son risk kanıtları: '+t.Evidence.join(' · '))
 if(t.Cluster)line('p','Benzer iş akışı grubu: '+t.Cluster+' (kimlik değil)')
 if(t.FirstSignalToAlertAckMS!=null)line('p','İlk sinyalden uyarı aktarımı onayına: '+duration(t.FirstSignalToAlertAckMS))
 else if(t.AlertsConfigured)line('p','Uyarı aktarımı onayı kaydedilmedi.')
 a.append(timelineDetails(id))
 if(t.SignatureDrafts&&t.SignatureDrafts.length){
  const s=suggestionTemplate.content.firstElementChild.cloneNode(true)
  for(const d of t.SignatureDrafts){
   const pre=document.createElement('pre');pre.textContent=d.YAML||''
   s.querySelector('.suggestion-list').append(pre)
  }
  a.append(s)
 }
 if(t.Games){
  const g=gameTemplate.content.firstElementChild.cloneNode(true)
  g.querySelector('.game-body').textContent=gameDetails(t.Games)
  a.append(g)
 }
 const links=document.createElement('div');links.className='links'
 const labels={report:'rapor',timeline:'zaman çizelgesi',related:'ilişkili'}
 for(const p of Object.keys(labels)){
  const link=document.createElement('a');link.href='/'+p+'?id='+encodeURIComponent(id);link.textContent=labels[p];links.append(link)
 }
 a.append(links)
 return a
}
async function refresh(){
budget().catch(()=>brain.textContent='Bütçe durumu kullanılamıyor')
const cfg=await (await fetch('/settings')).json()
const cap=cfg.tarpit
runtime.textContent=cfg.mode+' · '+(cfg.profile||'genel')+' · Gecikmeler '+cap.occupied+'/'+cap.capacity+' · Bırakılan '+cap.shed+' · Taşma istekleri '+cfg.overflow+' · Kenar '+JSON.stringify(cfg.edge)+' · Yerel taban '+JSON.stringify(cfg.baseline)
const res=await fetch('/weekly')
if(!res.ok)throw Error()
const s=await res.json()
kpiDiverted.textContent=percentText(s.Overview.Diverted,s.Overview.Requests)
kpiDivertedSub.textContent=ratio(s.Overview)
kpiCampaigns.textContent=Object.keys(s.Campaigns||{}).length
kpiCanaries.textContent=s.Overview.Canaries
kpiShadow.textContent=s.Overview.ShadowWrites
const cost=s.Overview.Cost
kpiCost.textContent=money(cost&&cost.USD)
kpiCostSub.textContent=cost&&cost.Interactions?'tahmini token '+cost.Tokens+' · '+cost.Interactions+' etkileşim':'tahmini token —'
renderSignals(s)
renderCoverage(s.Coverage)
games.hidden=!s.Overview.Games&&!cfg.endless_games
gamesBody.textContent=s.Overview.Games?gameDetails(s.Overview.Games):'Sonsuz Oyunlar: kayıtlı etkinlik yok.'
campaigns.replaceChildren()
for(const [id,t] of Object.entries(s.Campaigns||{}).sort((a,b)=>Date.parse(b[1].Last)-Date.parse(a[1].Last)))campaigns.append(campaignCard(id,t))
if(!campaigns.children.length){const p=document.createElement('p');p.className='card muted';p.textContent='Kayıtlı kampanya yok.';campaigns.append(p)}
}
async function update(){
try{if(!document.hidden)await refresh()}catch{kpiDiverted.textContent='—';kpiDivertedSub.textContent='Pano çevrimdışı · veriler eski olabilir'}
setTimeout(update,10000)
}update()</script>`
