// Runs only in the dedicated, user-opened first-party view. The official site
// owns the QR and authentication. Only the selected role's report is requested.
(() => {
  if (window !== top || location.origin !== 'https://ds.163.com' || !document.body) return {status:'waiting'}
  const key = Symbol.for('owcn.report.dialog')
  if (window[key]) return window[key]()
  const box = document.createElement('aside')
  box.style.cssText = 'position:fixed;z-index:2147483647;left:50%;top:50%;transform:translate(-50%,-50%);width:min(350px,90vw);'
  const root = box.attachShadow({mode:'closed'})
  const card = document.createElement('section')
  card.style.cssText = 'box-sizing:border-box;font:14px/1.6 "Microsoft YaHei UI",sans-serif;color:#183255;background:white;padding:16px 19px;border:1px solid #c4d6f3;border-radius:14px;box-shadow:0 6px 28px #1428462e;'
  root.append(card)
  let state = {status:'waiting'}, pending = false, before = '', requested = false
  let feedback = null, seenQR = 0, previousImage
  const line = (text,tag='div') => {
    const el = document.createElement(tag)
    el.textContent = text
    card.append(el)
    return el
  }
  const action = (name,fn) => {
    const el=line(name,'button')
    el.type='button'
    el.style.cssText='font:inherit;color:white;background:#2455d6;cursor:pointer;border:0;padding:7px 13px;border-radius:7px;display:block;width:100%;margin-top:9px;overflow-wrap:anywhere;'
    el.onclick=e=>{if(e.isTrusted) fn()}
  }
  const render = (status,text) => {
    state={status}
    // Do not mount any application element over the official login controls.
    // Only a completed role-list request with actual choices needs this view.
    if(status==='choose')document.body.append(box)
    else box.remove?.()
    card.replaceChildren()
    line('守望战报 · 国服','strong')
    line(text)
  }
  const cookie = name => {
    const piece=document.cookie.split(/;\s*/).find(v=>v.startsWith(name+'='))
    return piece ? piece.slice(name.length+1) : ''
  }
  const post = async (route,request) => {
    const feedbackStep=route.includes('getReportToken')?'authorize':'roles'
    const started=Date.now()
    feedback={step:feedbackStep,result:'failed',http:0,code:0,ms:0}
    const body=JSON.stringify(request)
    const api=await window.sig.default()
    const signature=JSON.parse(api.gen_sign(body))
    let res
    try {
      res=await fetch('https://inf.ds.163.com/v1/web/'+route,{
        method:'POST',credentials:'include',redirect:'error',cache:'no-store',
        signal:AbortSignal.timeout(12000),
        headers:{
          'Content-Type':'application/json;charset=UTF-8','GL-ClientType':'61',
          'GL-DeviceId':localStorage.getItem('ns-client-id')||localStorage.getItem('ds-website-uuid')||'',
          'GL-Uid':cookie('GOD_UUID'),'GL-X-XSRF-TOKEN':cookie('GL-XSRF-TOKEN'),
          'GL-CheckSum':signature.sign,'GL-Nonce':String(signature.timestamp)
        }, body
      })
    } catch (err) {
      feedback.ms=Date.now()-started
      if(err?.name==='TimeoutError')feedback.result='timeout'
      throw err
    }
    feedback.http=res.status
    feedback.ms=Date.now()-started
    const data=await res.json()
    feedback.code=Number.isSafeInteger(Number(data.code))?Number(data.code):0
    if(!res.ok||Number(data.code)!==200)throw Error('report unavailable')
    feedback.result='ok'
    return data.result
  }
  const retry = () => {
    render('retry',feedback?.http?'暂时无法读取战网授权。请确认官网已登录，再重新获取角色。':'官网授权服务没有响应。请检查网络后刷新登录页。')
  }
  const authorize = async (id,name) => {
    if(pending)return
    pending=true
    try{
      render('authorizing','正在验证所选角色，请稍候…')
      const r=await post('game/report/getReportToken',{appKey:'bn',roleId:id,server:'1',source:1,type:'yearly'})
      if(!r?.token || String(r.roleId||id)!==id) throw Error('role mismatch')
      state={status:'approved',role:id,name,token:r.token}
    }catch{retry()}finally{pending=false}
  }
  async function roles(){
    if(pending)return
    pending=true
    try {
      render('authorizing','正在读取已绑定的战网角色…')
      const result=await post('role-web/list/getRoleBindingListByAppKey',{appKey:'bn'})
      if(!Array.isArray(result))throw Error('roles unavailable')
      const choices=new Map()
      for(const raw of result.slice(0,30)){
        const p=raw?.appRoleDto||raw
        const id=String(p?.roleId||p?.role_id||'')
        if(/^[0-9]{1,20}$/.test(id))choices.set(id,String(p.nick||p.name||p.roleName||'战网角色').slice(0,60))
      }
      if(!choices.size){
        render('unbound','没有已绑定的战网角色。请先在网易大神 App 完成绑定。')
        return
      }
      render('choose','选择要查询的角色。战绩授权会加密保存在当前 Windows 账号下。')
      card.style.maxHeight='65vh'
      card.style.overflowY='auto'
      for(const [id,name] of choices){
        action('使用 '+name+'  ·  尾号 '+id.slice(-4),()=>authorize(id,name))
      }
    }catch{retry()}finally{pending=false}
  }
  const start=Date.now()
  const qrStage=()=>{
    const text=document.body.innerText||''
    const img=document.querySelector?.('img[alt="登录二维码"],img[aria-label="登录二维码"]')
    if(/二维码.{0,6}(失效|过期)|点击刷新二维码/.test(text))return 'qr-expired'
    if(/扫码失败|扫码异常|登录失败|登录异常|操作过于频繁/.test(text))return 'qr-rejected'
    if(/已扫码|扫码成功|手机上确认|手机端确认|等待确认/.test(text))return 'qr-scanned'
    if(img?.complete && img.naturalWidth>0){
      const r=img.getBoundingClientRect()
      if(r.width>90&&r.height>90&&r.top>=0&&r.left>=0&&r.bottom<=innerHeight+1&&r.right<=innerWidth+1){
        if(document.elementFromPoint){
          for(const px of [.08,.3,.5,.7,.92])for(const py of [.08,.3,.5,.7,.92]){
            if(px===.5&&py===.5)continue
            const topEl=document.elementFromPoint(r.left+px*r.width,r.top+py*r.height)
            if(topEl!==img && topEl!==img.parentElement)return 'qr-blocked'
          }
        }
        if(!seenQR||previousImage!==img){seenQR=Date.now();previousImage=img}
        return Date.now()-seenQR>65000?'qr-stalled':'qr-ready'
      }
    }
    seenQR=0
    if(Date.now()-start>9000)return 'qr-missing'
    return 'sign-in'
  }
  const report=()=>{
    if(!pending&&feedback){
      const event=feedback
      feedback=null
      return {...state,event}
    }
    return state
  }
  const tick=(command)=>{
    if(command==='check-roles'&&!pending&&!['approved','choose','authorizing'].includes(state.status)){
      roles()
      return state
    }
    if(state.status==='approved'){
      const approved=report()
      state={status:'authorizing'}
      return approved
    }
    const uid=cookie('GOD_UUID')
    if(!pending && !['choose','authorizing','unbound','unavailable'].includes(state.status)){
      if(uid && window.sig?.default && uid!==before){
        before=uid
        roles()
      }else{
        const next=qrStage()
        if(state.status!=='retry'||(!uid&&['qr-scanned','qr-expired','qr-rejected','qr-blocked'].includes(next))){
          if(state.status!==next)render(next,'')
        }
      }
      if(!requested && !uid && !seenQR && Date.now()-start>800){
        const b=[...document.querySelectorAll('button,a,[role=button],span')].find(el=>
          /^(登录|登录\/注册|注册\/登录|立即登录)$/.test(el.textContent.replace(/\s/g,''))&&el.getClientRects().length)
        if(b){requested=true;b.click()}
      }
      if(Date.now()-start>18000 && !window.sig?.default && state.status==='qr-missing'){
        render('unavailable','当前官网暂时无法提供战绩授权，请刷新页面或切换手动凭据。')
      }
    }
    return report()
  }
  Object.defineProperty(window,key,{value:tick})
  return tick()
})()
