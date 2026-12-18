// Exercise the isolated web flow without opening a browser or using a real account.
import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import vm from 'node:vm'
const source=fs.readFileSync(new URL('../internal/desktop/signin.js',import.meta.url),'utf8')
function fixture(roles){
 const buttons=[],requests=[]
 function element(type){
  const el={style:{},append(){},attachShadow:()=>element('shadow'),replaceChildren(){buttons.length=0}}
  if(type==='button')buttons.push(el)
  return el
 }
 const env={location:{origin:'https://ds.163.com'},document:{cookie:'GL-XSRF-TOKEN=fake; GOD_UUID=demo',body:element(),createElement:element,querySelectorAll:()=>[]},localStorage:{getItem:()=>''},AbortSignal,
 sig:{default:async()=>({gen_sign:()=>JSON.stringify({sign:'fake',timestamp:1})})},
 fetch:async(url,opt)=>{
  assert.equal(new URL(url).origin,'https://inf.ds.163.com')
  requests.push(JSON.parse(opt.body))
  const result=url.endsWith('getReportToken')?{roleId:'123',token:'test-only'}:roles
  return {ok:true,json:async()=>({code:200,result})}
 }}
 env.window=env.top=env
 const ctx=vm.createContext(env)
 return {buttons,requests,tick:()=>vm.runInContext(source,ctx),env}
}
const flush=()=>new Promise(done=>setImmediate(done))
test('非官网和子框架不能请求',()=>{
 const f=fixture([])
 f.env.location.origin='https://ds.163.com.example.org'
 assert.equal(f.tick().status,'waiting')
 f.env.location.origin='https://ds.163.com';f.env.top={}
 assert.equal(f.tick().status,'waiting')
 assert.equal(f.requests.length,0)
})
test('必须由本人选定绑定角色，结果只交付一次',async()=>{
 const f=fixture([{appRoleDto:{roleId:'123',nick:'演示#1200'}},{roleId:456,name:'另一个角色'}])
 f.tick();await flush();assert.equal(f.tick().status,'choose');assert.equal(f.buttons.length,2)
 f.buttons[0].onclick({isTrusted:false});assert.equal(f.requests.length,1)
 f.buttons[0].onclick({isTrusted:true});await flush()
 assert.equal(f.requests[1].roleId,'123')
 assert.equal(f.tick().token,'test-only')
 assert.equal(f.tick().token,undefined)
})
test('未绑定账号时可从应用底栏重试，官网页面无浮层按钮',async()=>{
 const f=fixture([]);f.tick();await flush()
 assert.equal(f.tick().status,'unbound')
 assert.equal(f.buttons.length,0)
 f.env[Symbol.for('owcn.report.dialog')]('check-roles');await flush()
 assert.equal(f.requests.length,2)
})

test('识别官网登录码并区分失效与手机确认，不将下载码当作登录码',async()=>{
 const f=fixture([])
 f.env.document.cookie=''
 f.env.document.body.innerText='下载大神'
 const qr={complete:true,naturalWidth:208,getBoundingClientRect:()=>({width:208,height:208,left:150,top:120,bottom:328,right:358})}
 f.env.innerHeight=600;f.env.innerWidth=900
 f.env.document.querySelector=selector=>selector.includes('登录二维码')&&f.env.document.body.innerText!=='下载大神'?qr:null
 assert.notEqual(f.tick().status,'qr-ready')
 f.env.document.body.innerText='扫码登录'
 assert.equal(f.tick().status,'qr-ready')
 f.env.document.body.innerText='二维码已失效 点击刷新'
 assert.equal(f.tick().status,'qr-expired')
 f.env.document.body.innerText='扫码成功 请在手机上确认'
 assert.equal(f.tick().status,'qr-scanned')
 assert.equal(f.requests.length,0)
})
test('手动重查角色只在请求时进行，重复点击不并发',async()=>{
 const f=fixture([{roleId:'123',nick:'测试#1234'}])
 f.env.document.cookie=''
 f.tick()
 f.env[Symbol.for('owcn.report.dialog')]('check-roles')
 f.env[Symbol.for('owcn.report.dialog')]('check-roles')
 await flush()
 assert.equal(f.requests.length,1)
 assert.equal(f.tick().status,'choose')
})

test('二维码、重试和失效状态下，官网页面上不存在程序浮层',async()=>{
 const f=fixture([])
 f.env.document.cookie=''
 const panels=new Set()
 f.env.document.body.append=el=>{panels.add(el);el.remove=()=>panels.delete(el)}
 f.env.innerWidth=940; f.env.innerHeight=540
 f.env.document.querySelector=()=>({complete:true,naturalWidth:208,getBoundingClientRect:()=>({width:208,height:208,top:159,left:146,right:354,bottom:367})})
 assert.equal(f.tick().status,'qr-ready')
 assert.equal(panels.size,0)
 f.env.document.body.innerText='二维码已过期'
 assert.equal(f.tick().status,'qr-expired')
 assert.equal(panels.size,0)
 f.env[Symbol.for('owcn.report.dialog')]('check-roles')
 await flush()
 assert.equal(panels.size,0)
})
test('新的登录码重新计算等待时间，状态码识别遮挡且容忍中心小标志',()=>{
 const f=fixture([])
 f.env.document.cookie=''
 f.env.innerWidth=940;f.env.innerHeight=540
 const img={complete:true,naturalWidth:208,getBoundingClientRect:()=>({width:208,height:208,top:159,left:146,right:354,bottom:367})}
 f.env.document.querySelector=()=>img
 // 仅覆盖正中心 (0.5, 0.5) 的官网小 Logo 不误报遮挡
 f.env.document.elementFromPoint=(x,y)=>Math.abs(x-250)<8&&Math.abs(y-263)<8?{}:img
 assert.equal(f.tick().status,'qr-ready')
 // 覆盖边缘或四象限大块遮挡物仍报 qr-blocked
 f.env.document.elementFromPoint=(x,y)=>x>288&&y>215?{}:img
 assert.equal(f.tick().status,'qr-blocked')
 f.env.document.elementFromPoint=()=>img
 assert.equal(f.tick().status,'qr-ready')
})
test('未登录误点重查失败后，仍能恢复感知二维码过期与扫码确认',async()=>{
 const f=fixture([])
 f.env.document.cookie=''
 f.env.innerWidth=940;f.env.innerHeight=540
 f.env.fetch=async()=>{const e=new Error('timeout');e.name='TimeoutError';throw e}
 const img={complete:true,naturalWidth:208,getBoundingClientRect:()=>({width:208,height:208,top:159,left:146,right:354,bottom:367})}
 f.env.document.querySelector=()=>img
 assert.equal(f.tick().status,'qr-ready')
 f.env[Symbol.for('owcn.report.dialog')]('check-roles')
 await flush()
 const failed=f.tick()
 assert.equal(failed.status,'retry')
 assert.equal(failed.event?.result,'timeout')
 f.env.document.body.innerText='二维码已过期'
 assert.equal(f.tick().status,'qr-expired')
})
