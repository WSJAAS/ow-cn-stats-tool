import { icon } from './icons.js'

const $ = id => document.getElementById(id)
const html = value => String(value ?? '').replace(/[&<>"']/g, ch=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]))
const dash = value => value === '' || value == null ? '—' : html(value)
const fmt = v => v === '' || v == null ? '—' : Number.isFinite(Number(v)) ? Math.round(Number(v)).toLocaleString('zh-CN') : '—'
const pct = v => v === '' || v == null || !Number.isFinite(Number(v)) ? '—' : Number(Number(v).toFixed(1)) + '%'
const button=(action,title,key,extra='')=>'<button type="button" title="'+html(title)+'" aria-label="'+html(title)+'" data-act="'+action+'" '+extra+'>'+icon(key)+'</button>'
const keys = ['tank','dps','healer']
const labels = {tank:'重装',dps:'输出',healer:'支援'}
const themeLabels = {system:'跟随系统',light:'浅色',dark:'深色'}
const autoTheme = matchMedia('(prefers-color-scheme: dark)')
const modes = {sport:'竞技',leisure:'休闲'}
const account = {signedIn:false,name:'',notice:''}
let prefs, lib={favorites:[],history:[]}, current=null, stack=[], detail=null
let mode='sport', page=1, matches=[], busy=0, viewID=0, suggestID=0
let mini=false, pin=false, toastTimer, candidates=[], selected=-1, lookupTimer
let listBusy=false, listError='', pageEnd=false, lastError='', retryFn=null
let authBusy=false

for(const el of document.querySelectorAll('[data-i]')){
 el.innerHTML=icon(el.dataset.i)
 if(el.title)el.setAttribute('aria-label',el.title)
}

async function api(action,params={}){
 let res
 try{
  res=await fetch('/api/'+action,{method:'POST',headers:{'Content-Type':'application/json','X-App-Token':window.__appKey},body:JSON.stringify(params),cache:'no-store'})
 }catch{throw Error('本机服务连接中断，请重新打开守望战报')}
 const data=await res.json()
 if(!res.ok){
  const e=Error(data.error||'操作未完成，请重试')
  e.code=res.status
  throw e
 }
 return data
}
const command=action=>api('window',{action})
function toast(text){
 clearTimeout(toastTimer)
 $('toast').textContent=text
 $('toast').hidden=!text
 toastTimer=setTimeout(()=>$('toast').hidden=true,3400)
}
function start(){busy++;$('progress').hidden=false}
function end(){busy=Math.max(0,busy-1);$('progress').hidden=busy===0}
function dialogError(e){
 if($('panel').open && $('formError')) $('formError').textContent=e.message
 else toast(e.message)
}
function tag(name){
 const i=name?.lastIndexOf('#')??-1
 return i<0?html(name):html(name.slice(0,i))+'<span class="tag">'+html(name.slice(i))+'</span>'
}
function closeDialog(el){
 if(el.open)el.close()
 el.classList.remove('logPanel')
 el.replaceChildren()
}
function closeScan(){
 if(!$('scanPane').open)return
 $('scanPane').close()
 command('cancel-login').catch(dialogError)
}
function closeAll(){closeResults();closeScan();closeDialog($('panel'));closeDialog($('score'))}
$('scanPane').addEventListener('cancel',e=>{e.preventDefault();closeScan()})
function panel(title,body){
 closeScan()
 closeDialog($('panel'))
 $('panel').innerHTML='<div class="dlgHead"><h2 id="panelTitle">'+html(title)+'</h2>'+button('panelClose','关闭','close')+'</div><div class="dialogBody">'+body+'<p class="formError" role="alert" id="formError"></p></div>'
 $('panel').showModal()
}
function apply(){
 const dark=prefs.theme==='system'?autoTheme.matches:prefs.theme==='dark'
 const theme=dark?'dark':'light'
 if(document.documentElement.dataset.theme!==theme){
  document.documentElement.dataset.theme=theme
  command(theme).catch(dialogError)
 }
 document.body.classList.toggle('collapsed',prefs.collapsed||innerWidth<=730)
 $('theme').innerHTML=icon(({system:'system',dark:'moon',light:'sun'})[prefs.theme])
 $('theme').title='主题 · '+themeLabels[prefs.theme]+'，点击切换'
 $('theme').setAttribute('aria-label',$('theme').title)
 $('alpha').value=prefs.opacity
 $('alphaValue').value=prefs.opacity+'%'
}
let saveChain=Promise.resolve()
function save(changes){
 saveChain=saveChain.catch(()=>{}).then(async()=>{
  const next=await api('settings',{settings:{...prefs,...changes}})
  prefs=next;apply()
 })
 return saveChain
}
async function cycleTheme(){
 const theme=({system:'light',light:'dark',dark:'system'})[prefs.theme]
 await save({theme})
 toast('主题已切换为'+themeLabels[theme])
}
autoTheme.addEventListener('change',()=>{if(prefs)apply()})
addEventListener('resize',()=>{if(prefs&&!mini)document.body.classList.toggle('collapsed',prefs.collapsed||innerWidth<=730)})

function libraryItems(items,history=false){
 return items.map(p=>`<div class="asideItem ${p.id===current?.player.id?'active':''}">
 <button data-act="player" data-id="${html(p.id)}" title="${html(p.name)}">
 ${history?'<span class="dot"></span>':'<span class="starred">'+icon('star',14)+'</span>'}
 <span class="grow"><span class="ellipsis" style="display:block">${html(p.note||p.name)}</span>${p.note?'<p class="ellipsis">'+html(p.name)+'</p>':''}</span>
 </button>${history?button('forget','从最近查询删除','close','class="del" data-id="'+html(p.id)+'"'):''}</div>`).join('')
}
function renderLibrary(){
 const {favorites,history}=lib
 $('account').innerHTML=`<span class="avatar ${account.signedIn?'online':''}">${account.signedIn?html(Array.from(account.name||'我')[0]):icon('user')}</span>
 <span class="grow"><b class="ellipsis">${account.signedIn?html(account.name||'我的战网'):'登录网易大神'}</b><small>${account.signedIn?'我的战绩':'扫码或手动凭据'}</small></span>${icon('chevron',14)}`
 $('library').innerHTML=(account.indexIssue?'<p class="formError" style="padding:10px 8px">临时模式 · 收藏与历史仅本次有效<br>'+html(account.indexIssue)+'</p>':'')+`<div class="groupHead">${icon('star',15)} 收藏夹 <span class="count">${favorites.length}</span></div>
 ${libraryItems(favorites)||'<p class="asideEmpty">点玩家名旁的星标<br>把常查的人放在这里</p>'}
 <div class="groupHead">${icon('history',15)} 最近查询 <span class="count"></span>${history.length?button('clearHistory','清空最近查询','clear'):''}</div>
 ${libraryItems(history,true)||'<p class="asideEmpty">还没有查询记录</p>'}`
}
async function refreshLibrary(){lib=await api('library');renderLibrary()}
function welcome(){
 const logged=account.signedIn
 return `<div class="welcome">
 <section class="scene"><div>
 <div class="eyebrow">守望先锋 · 国服</div>
 <h1>${logged?'查找玩家战绩':'登录网易大神'}</h1>
 <p>${logged?'输入完整战网名，查看赛季段位、<br>常用英雄和近期对局。':'使用已绑定战网的大神账号，<br>查看段位、近期对局和双方数据。'}</p>
 <div class="actions">${logged?'<button class="primary" data-act="focus">'+icon('search')+' 查询玩家</button>':
 '<button class="primary" data-act="login">'+icon('scan')+' 扫码登录</button><button class="alt" data-act="manual">'+icon('key')+' 手动凭据</button>'}</div></div></section>
 <div class="guide">
 <section class="guideItem"><span class="square">${icon('search',21)}</span><div><h3>按战网名查人</h3><p>可以直接粘贴含编号的聊天文本，也支持全角 ＃。</p></div><span class="example">示例玩家#1234</span></section>
 <section class="guideItem"><span class="square">${icon('history',21)}</span><div><h3>找回同局玩家</h3><p>输入昵称、数字 ID 或备注，搜索本机见过的玩家。</p></div><span class="example">仅本机记录</span></section>
 </div>
 <div class="footnote">${icon('lock',14)} 战绩凭据由当前 Windows 用户加密保存</div>
 </div>`
}
function badge(value){
 const colors={'青铜':'#a36c44','白银':'#8294ae','黄金':'#c48a23','白金':'#278caa','翡翠':'#169371','钻石':'#4689de','大师':'#8d59cf','宗师':'#c6637c','英杰':'#d04466'}
 const color=colors[value?.split(' ')[0]]||'#8597af'
 return '<span class="emblem" style="--rank:'+color+'">'+icon('trophy',17)+'</span>'
}
function roles(compact=false){
 return '<div class="roles">'+keys.map(k=>{
 const r=current.roles.find(v=>v.key===k)||{}
 return `<div class="role"><div class="roleHead">${icon(k,compact?13:15)} ${labels[k]}${!compact&&r.games?'<small>'+fmt(r.games)+' 场</small>':''}</div>
 ${compact?'<b>'+html(r.current||'未定级')+'</b>':
 '<div class="rankRow">'+badge(r.current)+'<div><strong>'+html(r.current||'未定级')+'</strong><small>最高 '+dash(r.peak)+'</small></div></div><div class="roleBottom"><span>胜率 <b>'+pct(r.win)+'</b></span><span>KDA <b>'+dash(r.kda)+'</b></span></div>'}
 </div>`
 }).join('')+'</div>'
}
function profile(){
 const p=current.player
 const meta=[current.title,current.level!==''?'等级 '+current.level:'',current.hours?current.hours+' 小时':''].filter(Boolean).map(html).join('　·　')
 const avatar=/^https:\/\/(ld5picproxy\.ds\.163\.com|img\.166\.net|d15f34w2p8l1cc\.cloudfront\.net)\//.test(current.icon)?'<img referrerpolicy="no-referrer" alt="" src="'+html(current.icon)+'">':''
 return `<div class="profile">
 ${stack.length?'<button class="back" data-act="back">'+icon('back',16)+' 返回 '+html(stack.at(-1).current.player.name)+'</button>':''}
 <div class="row player">
 <span class="avatar">${html(Array.from(p.name)[0])}${avatar}</span>
 <div class="grow"><div class="row"><h1 class="ellipsis" title="${html(p.name)}">${tag(p.name)}</h1>${p.note?'<span class="note ellipsis" title="'+html(p.note)+'">'+html(p.note)+'</span>':''}</div><p class="ellipsis">${meta||'国服 · 战网玩家'}</p></div>
 <nav>${button('favorite',p.favorite?'取消收藏':'收藏玩家','star',p.favorite?'class="starred"':'')}${button('note','编辑备注','edit')}${button('copy','复制战绩摘要','copy')}${button('refresh','刷新战绩','refresh')}</nav></div>
 ${current.warning?'<div class="notice">'+html(current.warning)+'</div>':''}
 <section class="summary">
 <div class="row spread"><h2>本赛季竞技</h2><small>${current.games!==''?fmt(current.games)+' 场　胜率 '+pct(current.win):'职责预选'}</small></div>
 ${roles()}
 <div class="heroes"><small>常用英雄</small>${current.heroes.map(h=>'<span class="hero" title="胜率 '+pct(h.win)+'">'+html(h.name||'未知')+(h.games?'<small>'+fmt(h.games)+' 场</small>':'')+'</span>').join('')||'<small>暂无英雄数据</small>'}</div>
 </section><section class="matches" id="matches"></section></div>`
}

function dateText(ts){
 if(!ts)return '—'
 const v=Number(ts),d=new Date(v<1e11?v*1000:v)
 if(Number.isNaN(d.getTime()))return '—'
 const pad=x=>String(x).padStart(2,'0')
 return pad(d.getMonth()+1)+'/'+pad(d.getDate())+' '+pad(d.getHours())+':'+pad(d.getMinutes())
}
const resultPill=r=>'<span class="result '+(r==='胜'?'win':r==='负'?'loss':'')+'">'+dash(r)+'</span>'
const kda=m=>[m.kill,m.assist,m.death].map(dash).join(' / ')
const score=m=>m.home!==''&&m.away!==''?dash(m.home)+' : '+dash(m.away):'—'
function renderMatches(){
 if(!$('matches'))return
 const tabs=Object.entries(modes).map(([k,v])=>'<button data-act="mode" data-mode="'+k+'" class="'+(mode===k?'active':'')+'">'+v+'</button>').join('')
 const rows=matches.map((m,i)=>`<button class="matchRow" data-act="detail" data-index="${i}" ${m.id?'':'disabled'}>
 <span class="row">${resultPill(m.result)}<span class="grow"><span class="map ellipsis" style="display:block">${dash(m.map)}</span><small>${dateText(m.begin)}</small></span></span>
 <span class="ellipsis">${dash(m.hero)}<small>${score(m)}</small></span>
 <span>${kda(m)}</span>
 <span class="num">${fmt(m.damage)}</span><span class="num">${fmt(m.heal)}</span><span class="num">${fmt(m.resist)}</span>${icon('chevron',14)}</button>`).join('')
 $('matches').innerHTML=`<div class="matchHead"><h2>近期对局</h2><div class="row">${listBusy?'<small>正在更新…</small>':''}<div class="switch">${tabs}</div></div></div>
 ${listError?'<div class="notice"><span class="grow">'+html(listError)+'</span><button data-act="retryList">重试</button></div>':''}
 ${rows?'<div class="matchRow heading"><span>结果 / 地图</span><span>英雄 / 比分</span><span>击杀 / 助攻 / 死亡</span><span class="num">伤害</span><span class="num">治疗</span><span class="num">抵挡</span><span></span></div>'+rows:
 '<div class="noData">'+(listBusy?'正在读取对局…':listError?'暂时无法显示对局':'暂无'+modes[mode]+'对局')+'</div>'}
 ${matches.length||page>1?'<div class="paging"><button data-act="prev" '+(listBusy||page<=1?'disabled':'')+'>上一页</button><small>第 '+page+' 页</small><button data-act="next" '+(listBusy||pageEnd?'disabled':'')+'>下一页</button></div>':''}`
}
function renderMini(){
 if(!current){
 $('miniBody').innerHTML='<div class="miniLogin"><span class="mark"></span><b>'+(account.signedIn?'输入战网名查询战绩':'登录网易大神')+'</b><button class="primary" data-act="'+(account.signedIn?'focus':'login')+'">'+(account.signedIn?'查询玩家':'扫码登录')+'</button></div>'
 $('miniHint').textContent='置顶小窗'
 return
 }
 const p=current.player
 const last=(current.recent||[]).slice(0,5),played=last.filter(m=>m.result)
 const total=k=>played.reduce((a,b)=>a+Number(b[k]||0),0)
 const ratio=played.length&&played.every(v=>v.kill!==''&&v.assist!==''&&v.death!=='')?((total('kill')+total('assist'))/Math.max(total('death'),1)).toFixed(2):'—'
 const wr=played.length?Math.round(played.filter(m=>m.result==='胜').length/played.length*100)+'%':'—'
 $('miniBody').innerHTML=`<div class="row"><h3 class="ellipsis">${tag(p.name)}</h3><small class="ellipsis grow">${html(p.note)}</small>${button('favorite',p.favorite?'取消收藏':'收藏玩家','star',p.favorite?'class="starred"':'')}${button('refresh','刷新','refresh')}</div>
 ${roles(true)}
 <div class="row spread"><div class="miniResults">${last.map(m=>resultPill(m.result)).join('')||'<small>'+(listBusy?'更新中…':'暂无对局')+'</small>'}</div><small>胜率 ${wr}　KDA ${ratio}</small></div>`
 $('miniHint').textContent=lastError||listError||('近 '+last.length+' 场'+modes[current.recentMode||mode])
}
function render(){
 const banner=lastError||account.notice
 $('main').innerHTML=(banner?'<div class="notice"><span class="grow">'+html(banner)+'</span><button data-act="'+(account.signedIn?'retry':'manual')+'">'+(account.signedIn?'重试':'登录')+'</button></div>':'')+(current?profile():welcome())
 renderMatches();renderMini();renderLibrary()
}
function showScore(info){
 const time=Number(info.duration)
 const duration=time>0?Math.floor(time/60)+'′'+String(time%60).padStart(2,'0')+'″':''
 const section=(title,team,bans)=>`<section><div class="teamHeading"><strong>${title} · ${team.length} 人</strong><small class="ellipsis">${bans.length?'禁用　'+bans.map(html).join(' / '):''}</small></div>
 <div class="tableWrap"><table><thead><tr><th>玩家</th><th>英雄</th><th>段位</th><th>击 / 助 / 死</th><th>伤害</th><th>治疗</th><th>抵挡</th><th>承伤</th><th>受疗</th></tr></thead>
 <tbody>${team.map(v=>`<tr class="${v.id===current.player.id?'self':''}"><td>${v.id&&v.name&&v.id!==current.player.id?'<button data-act="chain" title="'+html(v.name)+'" data-id="'+html(v.id)+'">'+tag(v.name)+'</button>':dash(v.name)}</td>
 <td>${dash(v.hero)}</td><td>${dash(v.rank)}</td><td>${kda(v)}</td><td>${fmt(v.damage)}</td><td>${fmt(v.heal)}</td><td>${fmt(v.resist)}</td><td>${fmt(v.taken)}</td><td>${fmt(v.received)}</td></tr>`).join('')}</tbody></table></div></section>`
 detail=info
 $('score').innerHTML=`<div class="dlgHead">${resultPill(info.result)}<h2 id="scoreTitle">${html(info.map||'单局明细')}　${score(info)}</h2><small>${duration}</small>${button('scoreClose','关闭明细','close')}</div><div class="dialogBody">${section('我方',info.team,info.bans)}${section('对方',info.enemy,info.enemyBans)}<p class="small">点击蓝色玩家名查看战绩，可返回这场对局。</p></div>`
 if(!$('score').open)$('score').showModal()
}
async function expired(){
 const data=await api('status')
 if(data.signedIn)return false
 setAccount(data)
 resetView();closeAll();render()
 return true
}
function setAccount(data){
 Object.assign(account,{signedIn:data.signedIn,name:data.name,notice:data.notice||'',indexIssue:data.indexIssue||''})
 prefs=data.settings
 apply()
}
function resetView(){
 viewID++
 stack=[];current=null;matches=[];detail=null;page=1;mode='sport';pageEnd=false;lastError='';listError='';listBusy=false;retryFn=null
}
async function loadPlayer(target,link=false,refresh=false){
 if(!account.signedIn){openLogin();return}
 const prev=link&&current?{current,mode,page,matches,detail,scroll:$('main').scrollTop,pageEnd}:null
 const sid=++viewID
 start();closeResults()
 try{
  const profile=await api('profile',{...target,refresh})
  if(sid!==viewID)return
  if(prev){stack.push(prev);if(stack.length>20)stack.shift()}
  else if(!refresh)stack=[]
  closeAll()
  if(refresh&&current){
    profile.recent=current.recent;profile.recentMode=current.recentMode
  }else{matches=[];page=1;mode='sport';pageEnd=false}
  current=profile;detail=null;lastError='';listError='';retryFn=null;listBusy=true
  $('query').value='';$('query').blur()
  render()
  if(!refresh)$('main').scrollTop=0
  await Promise.all([loadMatches(mode,page,refresh),refreshLibrary()])
 }catch(e){
  if(sid!==viewID)return
  if(e.code===422&&await expired())return
  if($('score').open){$('score').querySelector('.dialogBody>p').textContent=e.message;return}
  lastError=e.message;retryFn=()=>loadPlayer(target,link,true)
  if(mini)toast(e.message)
  render()
 }finally{end()}
}
async function loadMatches(nextMode,nextPage,refresh=false){
 if(!current)return
 const sid=++viewID
 listBusy=true;listError='';renderMatches();start()
 try{
  const data=await api('matches',{id:current.player.id,mode:nextMode,page:nextPage,refresh})
  if(sid!==viewID)return
  if(nextPage>1&&!data.length){pageEnd=true;toast('已经是最后一页');return}
  matches=data;mode=nextMode;page=nextPage;pageEnd=false
  if(page===1){current.recent=data.slice(0,5);current.recentMode=mode}
 }catch(e){
  if(sid!==viewID)return
  if(e.code===422&&await expired())return
  listError=e.message
  retryFn=()=>loadMatches(nextMode,nextPage,true)
 }finally{
  end()
  if(sid===viewID){listBusy=false;renderMatches();renderMini()}
 }
}
async function showDetail(index){
 const m=matches[index]
 if(!m||!current)return
 const sid=viewID
 start()
 try{
  const info=await api('detail',{id:current.player.id,match:m.id})
  if(sid===viewID&&!mini)showScore(info)
 }catch(e){if(sid===viewID&&!(e.code===422&&await expired()))toast(e.message)}
 finally{end()}
}
function goBack(){
 const prev=stack.pop();if(!prev)return
 viewID++
 ;({current,mode,page,matches,detail,pageEnd}=prev)
 lastError='';listError='';listBusy=false;render()
 $('main').scrollTop=prev.scroll
 if(detail)showScore(detail)
}

function openLogin(manual=false){
 if(mini){command('main').then(()=>{mini=false;openLogin(manual)}).catch(dialogError);return}
 if(!manual){
  if($('scanPane').open)return
  closeAll()
  scanStatus('waiting')
  $('scanPane').showModal()
  command('login').catch(e=>{closeScan();toast(e.message)})
  return
 }
 panel(account.signedIn?'更新登录':'登录网易大神',`
 <div class="switch"><button data-act="loginPanel">官网扫码</button><button data-act="manual" class="active">手动凭据</button></div>
 <form id="authForm" autocomplete="off">
 <label>角色 ID<input id="role" maxlength="20" inputmode="numeric" placeholder="role_id · 粘贴 JSON 时可留空" autocomplete="off"></label>
 <label>战绩 Token 或凭据 JSON<input id="token" required maxlength="16384" type="password" placeholder="粘贴已有凭据" autocomplete="new-password" spellcheck="false"></label>
 <p class="help">支持 role_id 或 roleId 与 token 两个字段，也可粘贴含 result 的 JSON。请勿填写账号密码或整段 Cookie。</p>
 <button type="submit" class="primary">验证并登录</button></form>
 <div class="helpBox">${icon('shield',17)}<span>仅保存一个账号的战绩授权，由当前 Windows 用户加密。验证成功后才会替换已有凭据。</span></div>`)
 if(manual)$('role').focus()
}
function openSettings(){
 const key=(id,title,value,hint)=>`<label>${title}<input id="${id}" value="${html(value)}" maxlength="28" placeholder="${hint}" autocomplete="off" spellcheck="false"></label>`
 panel('账号与设置',`
 <div class="row"><span class="avatar ${account.signedIn?'online':''}">${icon('user')}</span>
 <div class="grow"><b class="ellipsis" style="display:block">${html(account.name|| (account.signedIn?'已保存账号':'未登录'))}</b><small>网易大神 · 国服</small></div>
 ${account.signedIn?'<button class="text link" data-act="check">验证登录</button><button class="text" data-act="logout">退出登录</button>':'<button class="secondary" data-act="loginPanel">登录</button>'}</div>
 <form id="settingsForm">
 <label>外观<select id="selTheme">${Object.entries(themeLabels).map(([key,label])=>'<option value="'+key+'" '+(prefs.theme===key?'selected':'')+'>'+label+'</option>').join('')}</select></label>
 <div class="pair">${key('keyMain','主窗显隐',prefs.mainKey,'Ctrl+Shift+O')}${key('keyMini','小窗切换',prefs.miniKey,'Ctrl+Shift+M')}</div>
 <p class="small">全局热键默认关闭。输入组合键后保存启用，留空即关闭。</p>
 <label class="row"><input id="exitOnClose" type="checkbox" ${prefs.exitOnClose?'checked':''}>点 × 直接退出，取消勾选则收到托盘</label>
 <button class="primary" type="submit">保存设置</button>
 </form>
 <button class="secondary" data-act="logs">${icon('list')} 诊断日志 ${icon('chevron',14)}</button>
 <div class="row spread">${account.signedIn?'<button class="text" data-act="loginPanel">更换账号</button>':''}<button class="text" data-act="purge">清空本地玩家记录</button><button class="text" data-act="exit">退出程序</button></div>`)
}
function confirmAction(title,text,act,caption){
 panel(title,'<p class="help">'+html(text)+'</p><div class="actionsRight"><button data-act="panelClose">取消</button><button class="danger" data-act="'+act+'">'+html(caption)+'</button></div>')
}
function showNote(){
 panel('玩家备注','<form id="noteForm"><label>'+html(current.player.name)+'<input id="note" maxlength="64" placeholder="例如 常用重装" value="'+html(current.player.note)+'"></label><button class="primary">保存备注</button></form>')
 $('note').select()
}
async function annotate(note,favorite){
 const id=current.player.id
 lib=await api('annotate',{id,note,favorite})
 if(current?.player.id===id)Object.assign(current.player,{note:note.trim(),favorite})
 for(const item of stack)if(item.current.player.id===id)Object.assign(item.current.player,{note:note.trim(),favorite})
 closeDialog($('panel'));render()
}
async function afterLogin(data){
 closeAll();resetView();setAccount(data)
 await refreshLibrary();render()
 await loadPlayer({self:true})
}
async function submitForm(e){
 e.preventDefault()
 const form=e.target
 if(form.id==='search'){
  if(e.isComposing)return
  if(selected>=0&&candidates[selected])return choose(candidates[selected])
  const text=$('query').value.trim()
  if(!text){$('query').focus();return lookup()}
  return lookup(true)
 }
 const submit=form.querySelector('button[type=submit]')||form.querySelector('button')
 if(!submit||submit.disabled)return
 submit.disabled=true
 if($('formError'))$('formError').textContent=''
 try{
  if(form.id==='noteForm')await annotate($('note').value,current.player.favorite)
  else if(form.id==='settingsForm'){
   await save({theme:$('selTheme').value,mainKey:$('keyMain').value.trim(),miniKey:$('keyMini').value.trim(),exitOnClose:$('exitOnClose').checked})
   closeDialog($('panel'));toast('已保存设置')
  }else if(form.id==='authForm'){
   if(authBusy)return
   authBusy=true;submit.textContent='正在验证…'
   const payload={role:$('role').value.trim(),token:$('token').value.trim()}
   $('token').value=''
   await afterLogin(await api('login',payload))
  }
 }finally{
  submit.disabled=false
  if(form.id==='authForm'){submit.textContent='验证并登录';authBusy=false}
 }
}
document.addEventListener('submit',e=>submitForm(e).catch(dialogError))
function closeResults(){
 clearTimeout(lookupTimer);suggestID++;candidates=[];selected=-1
 $('results').hidden=true;$('query').setAttribute('aria-expanded','false')
}
async function choose(p){
 closeResults()
 if(!p)return
 if(!account.signedIn){$('query').value=p.name;openLogin();return}
 await loadPlayer(p.id?{id:p.id}:{name:p.name})
}
async function lookup(submit=false){
 clearTimeout(lookupTimer)
 const seq=++suggestID,q=$('query').value
 let rows
 try{rows=await api('suggest',{name:q})}
 catch(e){if(seq===suggestID){closeResults();if(submit)toast(e.message)}return}
 if(seq!==suggestID)return
 if(submit&&q.trim()&&rows.length===1)return choose(rows[0])
 if(!rows.length&&!q.trim()){closeResults();return}
 candidates=rows;selected=-1
 $('results').innerHTML=rows.length?rows.map((p,i)=>`<button type="button" data-act="candidate" data-index="${i}"><span class="ellipsis">${tag(p.name)}</span>${p.note?'<span class="note ellipsis">'+html(p.note)+'</span>':''}<small>${p.favorite?'收藏':p.last?'历史':p.id?'同局':'查战网名'}</small></button>`).join(''):'<p>本机未找到该玩家，请输入完整的 昵称#编号。</p>'
 $('results').hidden=false;$('query').setAttribute('aria-expanded','true')
}
$('query').addEventListener('input',e=>{
 closeResults()
 if(!e.isComposing)lookupTimer=setTimeout(()=>lookup().catch(dialogError),160)
})
$('query').addEventListener('focus',()=>lookup().catch(dialogError))
$('query').addEventListener('keydown',e=>{
 if(e.key==='Escape'){closeResults();$('query').blur();return}
 if(!['ArrowDown','ArrowUp'].includes(e.key)||!candidates.length||e.isComposing)return
 e.preventDefault()
 selected=(selected+(e.key==='ArrowUp'?(selected<0?0:-1):1)+candidates.length)%candidates.length
 for(const [i,el] of [...$('results').children].entries()){
  el.classList.toggle('selected',i===selected)
  if(i===selected)el.scrollIntoView({block:'nearest'})
 }
})
document.addEventListener('keydown',e=>{
 if(e.isComposing)return
 if(e.ctrlKey&&e.key.toLowerCase()==='k'&&!document.querySelector('dialog[open]')){
  e.preventDefault();$('query').focus();$('query').select()
 }
 if(e.key==='Escape'&&!document.querySelector('dialog[open]')&&e.target.id!=='query'){
  if(mini)command('hide').catch(dialogError)
  else if(stack.length)goBack()
 }
})
// Route edge gestures to Windows so sizing respects the OS and monitor scale.
$('edges').innerHTML=['nw','n','ne','w','','e','sw','s','se'].map(d=>d?'<i data-edge="'+d+'" style="cursor:'+d+'-resize"></i>':'<span></span>').join('')
document.addEventListener('mousedown',e=>{
 if(!e.target.closest('#search'))closeResults()
 if(e.button!==0)return
 let act=e.target.dataset.edge||e.target.closest('#drag,#resize')?.id
 if(!mini&&e.target.closest('#bar,.dlgHead,.scanHead')&&!e.target.closest('button,#search')){
  // Windows captures mouse-up during a move, so handle the second press here.
  act=e.detail===2?'maximize':'drag'
 }
 if(act){e.preventDefault();command(act).catch(dialogError)}
})
$('alpha').oninput=()=>{$('alphaValue').value=$('alpha').value+'%'}
$('alpha').onchange=()=>save({opacity:Number($('alpha').value)}).catch(dialogError)
for(const id of ['panel','score']){
 const el=$(id)
 el.addEventListener('cancel',()=>{if(id==='score')detail=null;setTimeout(()=>{if(!el.open)el.replaceChildren()},0)})
 el.addEventListener('click',e=>{
  if(e.target!==el)return
  const r=el.getBoundingClientRect()
  if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom){closeDialog(el);if(id==='score')detail=null}
 })
}
document.addEventListener('error',e=>{if(e.target.tagName==='IMG')e.target.remove()},true)

async function click(el){
 const {act,id,index}=el.dataset
 switch(act){
 case 'focus':$('query').focus();$('query').select();break
 case 'collapse':
  if(innerWidth<=730)document.body.classList.toggle('collapsed')
  else await save({collapsed:!prefs.collapsed})
  break
 case 'main':case 'mini':case 'pin':case 'hide':case 'minimize':case 'maximize':case 'close':case 'exit':
  await command(act);break
 case 'theme':await cycleTheme();break
 case 'settings':openSettings();break
 case 'logs':await openLogs();break
 case 'filterLog':logFilter=el.dataset.filter;showLogs();break
 case 'reloadLogs':await refreshLogs();break
 case 'clearLogs':confirmAction('清空诊断日志','清除当前日志和上一份归档。已导出的报告会保留。','confirmClearLogs','清空日志');break
 case 'confirmClearLogs':await api('logs-clear',{confirm:true});await openLogs();break
 case 'exportLogs':{
   const {path}=await api('logs-export')
   if($('logExport')){$('logExport').hidden=false;$('logExport').textContent='已导出　'+path}
   break
 }
 case 'copyLogs':{
  const text=logSlice().slice(0,30).map(logLine).join('\n')||'暂无诊断记录'
  try{await navigator.clipboard.writeText(text);$('logExport').textContent='已复制当前筛选中的最近 30 条以内记录'}
  catch{$('logExport').textContent=text}
  $('logExport').hidden=false
  break
 }
 case 'account':
  if(account.signedIn)await loadPlayer({self:true})
  else openLogin()
  break
 case 'loginPanel':openLogin();break
 case 'manual':openLogin(true);break
 case 'login':openLogin();break
 case 'scanClose':closeScan();break
 case 'qr-refresh':case 'check-roles':
  el.disabled=true
  try{await command(act)}catch(e){$('scanStatus').textContent=e.message}
  finally{setTimeout(()=>{el.disabled=false},1500)}
  break
 case 'logout':confirmAction('退出登录','将删除本机战绩授权。收藏、备注和查询记录会保留。','logoutYes','退出登录');break
 case 'logoutYes':
  setAccount(await api('logout'));resetView();closeAll();render();toast('已退出登录');break
 case 'check':
  el.disabled=true;el.textContent='验证中…'
  try{
   setAccount(await api('check'));renderLibrary();$('formError').textContent='登录有效'
  }catch(e){if(e.code===422&&await expired())return;throw e}
  finally{el.disabled=false;el.textContent='验证登录'}
  break
 case 'quick':
  panel('收藏与历史','<div>'+libraryItems(lib.favorites)+libraryItems(lib.history.filter(p=>!p.favorite))+(lib.favorites.length+lib.history.length?'':'<p class="asideEmpty">还没有收藏或查询记录</p>')+'</div>')
  break
 case 'candidate':await choose(candidates[Number(index)]);break
 case 'player':
  closeDialog($('panel'));if(innerWidth<=730)document.body.classList.add('collapsed')
  await loadPlayer({id});break
 case 'chain':await loadPlayer({id},true);break
 case 'back':goBack();break
 case 'favorite':await annotate(current.player.note,!current.player.favorite);break
 case 'note':showNote();break
 case 'forget':lib=await api('history',{id});closeDialog($('panel'));renderLibrary();break
 case 'clearHistory':confirmAction('清空最近查询','只清空最近查询列表，保留收藏、备注和本地玩家索引。','historyYes','清空最近查询');break
 case 'historyYes':lib=await api('history');closeDialog($('panel'));renderLibrary();break
 case 'purge':confirmAction('清空本地玩家记录','删除全部收藏、备注、查询历史和同局索引。此操作无法撤销。','purgeYes','全部清空');break
 case 'purgeYes':lib=await api('clear',{confirm:true});resetView();closeAll();render();break
 case 'copy':{
  const summary=current.player.name+' · 国服竞技\n'+keys.map(k=>labels[k]+' '+(current.roles.find(r=>r.key===k)?.current||'未定级')).join('  /  ')+'\n胜率 '+pct(current.win)+' · '+fmt(current.games)+' 场'
  try{await navigator.clipboard.writeText(summary);toast('已复制战绩摘要')}
  catch{panel('战绩摘要','<p style="user-select:text;white-space:pre-line">'+html(summary)+'</p>')}
  break
 }
 case 'refresh':await loadPlayer({id:current.player.id},false,true);break
 case 'mode':if(el.dataset.mode!==mode)await loadMatches(el.dataset.mode,1);break
 case 'next':await loadMatches(mode,page+1);break
 case 'prev':await loadMatches(mode,page-1);break
 case 'detail':await showDetail(Number(index));break
 case 'retryList':case 'retry':if(retryFn)await retryFn();break
 case 'scoreClose':closeDialog($('score'));detail=null;break
 case 'panelClose':closeDialog($('panel'));break
 }
}
document.addEventListener('click',e=>{
 const el=e.target.closest('button[data-act]')
 if(el&&!el.disabled)click(el).catch(dialogError)
})
addEventListener('desktop',e=>{
 const info=e.detail
 if(info.kind==='view'){
  if(mini!==info.mini){closeAll();toast('')}
  mini=info.mini;pin=info.pin
  document.body.classList.toggle('mini',mini)
  document.body.classList.toggle('maximized',info.maximized)
  $('maximize').innerHTML=icon(info.maximized?'restore':'maximize')
  $('maximize').title=info.maximized?'还原':'最大化'
  $('maximize').setAttribute('aria-label',$('maximize').title)
  $('query').placeholder=mini?'战网名#编号 / 本地昵称':'战网名#编号，或搜索本地昵称、备注'
  $('pin').setAttribute('aria-pressed',String(pin))
  $('pin').title=pin?'取消主窗口置顶':'主窗口置顶'
  renderMini()
 }
 if(info.kind==='settings')openSettings()
 if(info.kind==='open-login')openLogin()
 if(info.kind==='login-status')scanStatus(info.message)
 if(info.kind==='login-error'){closeScan();lastError=info.message;render();toast(info.message)}
 if(info.kind==='theme')cycleTheme().catch(dialogError)
 if(info.kind==='signed-in')api('status').then(afterLogin).catch(dialogError)
 if(info.kind==='warn'||info.kind==='cancel')toast(info.message)
})
async function init(){
 const [data,library]=await Promise.all([api('status'),api('library')])
 lib=library
 setAccount(data);render()
 await command('ready')
 if(account.signedIn)await loadPlayer({self:true})
}
init().catch(()=>{$('fatal').hidden=false})

function scanStatus(stage){
 const messages={
  waiting:'正在加载官网登录页…','sign-in':'等待官网显示登录码，请勿扫描下载码。',
  'qr-ready':'用大神 App 首页右上角的扫一扫，扫描登录框内的大码。',
  'qr-missing':'未检测到有效登录码，请刷新或选官网短信登录。',
  'qr-blocked':'登录码被遮挡，请在官网刷新二维码或切换短信登录。',
  'qr-scanned':'官网已收到扫码，请在手机上确认登录。',
  'qr-stalled':'仍未收到登录确认，请刷新二维码或使用官网短信登录。',
  'qr-rejected':'官网登录异常，请按页面提示操作或刷新。',
  'qr-expired':'二维码已过期，请刷新后重新扫码。',
  authorizing:'正在联系网易大神…',choose:'请选择已绑定的战网角色。',approved:'正在验证战绩权限…',
  retry:'获取角色失败，请确认官网已登录并重试。',unbound:'请先在网易大神 App 绑定战网角色。',unavailable:'授权组件暂时不可用，请切换手动凭据。'
 }
 $('scanStatus').textContent=messages[stage]||messages.waiting
 $('scanStatus').classList.toggle('scanWarning',['qr-missing','qr-blocked','qr-stalled','qr-expired','qr-rejected','retry','unavailable'].includes(stage))
 $('newQR').hidden=['choose','authorizing','approved'].includes(stage)
 $('readRoles').hidden=['choose','authorizing','approved'].includes(stage)
}

const logNames={
 'qr-blocked':'登录码被遮挡',
 website:'网易大神官网','web-account':'官网账号服务','web-passport':'网易通行证','web-qr':'官网二维码服务','web-poll':'官网扫码状态查询','web-permission':'官网授权服务',
 startup:'启动程序',index:'玩家索引',window:'打开主窗口',ready:'界面就绪',dictionary:'英雄与地图字典',
 'login-panel':'打开扫码面板','login-cancelled':'关闭扫码面板','login-timeout':'登录等待超时',waiting:'加载登录页面','sign-in':'等待官网登录',
 'qr-ready':'登录码已加载','qr-expired':'登录码已过期','qr-refresh':'刷新登录码','qr-missing':'未检测到登录码','qr-scanned':'官网收到扫码','qr-rejected':'官网提示异常','qr-stalled':'官网仍未确认',
 'page-loaded':'官网加载','page-failed':'官网加载失败','website-confirmed':'官网已确认','check-roles':'手动检查角色',roles:'读取绑定角色',choose:'等待选择战网角色',unbound:'未绑定战网',
 authorize:'请求战绩授权',authorizing:'等待授权服务',approved:'获取战绩授权',retry:'请重新检查角色',unavailable:'登录组件不可用',validate:'验证本人战绩',manual:'手动凭据格式',
 'signed-in':'保存登录状态',check:'检查账号',logout:'退出登录',search:'查找战网玩家',card:'读取资料卡',summary:'本赛季统计',matches:'对局列表',detail:'单局详情',profile:'玩家资料完成',
 hotkey:'注册热键',settings:'保存设置',mini:'切到小窗',main:'切到主窗','clear-history':'清除历史',shutdown:'退出程序','session-lost':'凭据已失效'
}
const logLabels={ok:'成功',waiting:'等待中',warning:'需检查',failed:'失败',denied:'权限不足',expired:'已过期',offline:'网络异常',timeout:'超时',busy:'限流',invalid:'输入异常',empty:'空结果',cancelled:'取消',cached:'缓存',blocked:'受限',partial:'部分成功',stale:'过期响应',retry:'重试',format:'格式变化',unavailable:'不可用'}
let journal={entries:[],session:''},logFilter='current'
const isIssue=row=>!['ok','waiting','cached','cancelled','empty'].includes(row.result)
function logSlice(){
 return journal.entries.filter(row=>{
  if(logFilter==='current')return row.session===journal.session
  if(logFilter==='issue')return isIssue(row)
  if(logFilter==='login')return /^(qr-|login-|page-|sign-|check-|web|waiting|roles|choose|unbound|authorize|authorizing|approved|retry|unavailable|validate|manual|signed-in|logout|session-lost)/.test(row.step)
  if(logFilter==='stats')return ['search','card','summary','matches','detail','profile','dictionary'].includes(row.step)
  return true
 })
}
function logTime(row){
 const d=new Date(row.at),pad=v=>String(v).padStart(2,'0')
 return pad(d.getMonth()+1)+'/'+pad(d.getDate())+' '+pad(d.getHours())+':'+pad(d.getMinutes())+':'+pad(d.getSeconds())
}
function logCode(row){return [row.http?'HTTP '+row.http:'',row.code?'业务码 '+row.code:''].filter(Boolean).join(' · ')}
function logLine(row){return [logTime(row),logNames[row.step]||row.step,logLabels[row.result]||row.result,logCode(row),row.ms?row.ms+' ms':''].filter(Boolean).join('  ')}
function showLogs(){
 if(!$('logRows'))return
 const rows=logSlice()
 const groups={current:'本次启动',all:'全部',issue:'异常',login:'登录',stats:'战绩'}
 $('logFilter').innerHTML=Object.entries(groups).map(([k,label])=>'<button data-act="filterLog" data-filter="'+k+'" class="'+(logFilter===k?'active':'')+'">'+label+'</button>').join('')
 $('logInfo').textContent=(journal.volatile?'日志目录暂不可写，当前记录仅在内存中　':'')+rows.length+' 条 · '+rows.filter(isIssue).length+' 条异常'
 $('logRows').innerHTML=rows.map(row=>`<div class="logRow">
 <time>${logTime(row)}</time><span class="ellipsis">${html(logNames[row.step]||row.step)}</span>
 <span class="state ${isIssue(row)?'loss':row.result==='ok'?'win':''}">${html(logLabels[row.result]||row.result)}</span>
 <span class="logCode">${html(logCode(row)||'—')}</span><small>${row.ms?row.ms+' ms':'—'}</small>
 </div>`).join('')||'<div class="noData">暂无符合条件的记录</div>'
}
async function refreshLogs(){journal=await api('logs');showLogs()}
async function openLogs(){
 logFilter='current'
 panel('诊断日志',`
 <div class="row spread"><div class="switch" id="logFilter"></div>${button('reloadLogs','刷新日志','refresh')}</div>
 <div class="row spread"><small id="logInfo"></small><small>最新在前 · 最多 200 条</small></div>
 <div id="logRows"></div>
 <div class="small">仅记录事件、结果、状态码和耗时。二维码、凭据、玩家名和请求原文不会写入日志。</div>
 <div id="logExport" hidden></div>
 <div class="row"><button data-act="settings">${icon('back',15)}设置</button><button class="text" data-act="clearLogs">清空日志</button><div class="grow"></div><button class="secondary" data-act="copyLogs">复制摘要</button><button class="primary" data-act="exportLogs">导出 JSON</button></div>`)
 $('panel').classList.add('logPanel')
 await refreshLogs()
}
