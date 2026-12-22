// Desktop frontend state machine and DOM controller.
import { icon } from './icons.js'
import {
  MODES,
  SCAN_BUSY_STAGES,
  SCAN_MESSAGES,
  SCAN_WARNING_STAGES,
  THEME_LABELS,
  copySummaryText,
  esc,
  filterLogs,
  formatLogLine,
  isSamePlayer,
  partyNames,
} from './format.js'
import {
  iconBtn,
  miniHintText,
  renderAccountButton,
  renderCandidates,
  renderConfirmBody,
  renderLibraryView,
  renderLogsContent,
  renderLogsShell,
  renderMainView,
  renderManualLoginBody,
  renderMatchCells,
  renderMatchesSection,
  renderMiniBody,
  renderNoteBody,
  renderPlayerHeader,
  renderQuickListView,
  renderScoreDialog,
  renderSettingsBody,
} from './views.js'

const $ = id => document.getElementById(id)
const autoTheme = matchMedia('(prefers-color-scheme: dark)')

const state = {
  account: { signedIn: false, name: '', notice: '', indexIssue: '' },
  prefs: null,
  lib: { favorites: [], history: [] },
  current: null,
  stack: [],
  mode: 'sport',
  page: 1,
  matches: [],
  pageEnd: false,
  filter: { result: 'all', hero: '' },
  detail: null,
  scoreSort: { key: '', dir: 'desc' },
  tokens: { profile: 0, matches: 0, detail: 0, suggest: 0 },
  busy: { count: 0, list: false, auth: false, fav: false, chainId: '' },
  errors: { profile: '', list: '', detail: '', retryProfile: null, retryList: null },
  ui: {
    mini: false,
    pin: false,
    maximized: false,
    hotkeyIssue: '',
    candidates: [],
    selected: -1,
    composing: false,
    logFilter: 'current',
    journal: { entries: [], session: '' },
  },
}

let toastTimer = null
let lookupTimer = null
let saveChain = Promise.resolve()
let backdropDownTarget = null
let rowJob = null

for (const el of document.querySelectorAll('[data-i]')) {
  el.innerHTML = icon(el.dataset.i)
  if (el.title) el.setAttribute('aria-label', el.title)
}

function raisePopover(el) {
  if (!el) return
  el.hidden = false
  if (typeof el.showPopover === 'function') {
    try {
      if (el.matches(':popover-open')) el.hidePopover()
      el.showPopover()
    } catch {}
  }
}

function dropPopover(el) {
  if (!el) return
  el.hidden = true
  if (typeof el.hidePopover === 'function') {
    try {
      if (el.matches(':popover-open')) el.hidePopover()
    } catch {}
  }
}

function syncTopOverlays() {
  if (state.busy.count > 0) raisePopover($('progress'))
}

async function api(action, params = {}, signal) {
  let res
  try {
    res = await fetch('/api/' + action, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-App-Token': window.__appKey },
      body: JSON.stringify(params),
      cache: 'no-store',
      signal,
    })
  } catch {
    throw Error('本机服务连接中断，请重新打开飞天小鱿')
  }
  let data
  try {
    data = await res.json()
  } catch {
    throw Error(res.ok ? '本机服务响应格式异常，请重试' : '操作未完成（HTTP ' + res.status + '）')
  }
  if (!res.ok) {
    const err = Error(data?.error || '操作未完成，请重试')
    err.code = res.status
    throw err
  }
  return data
}

const command = action => api('window', { action })

function toast(text) {
  clearTimeout(toastTimer)
  const el = $('toast')
  el.textContent = text || ''
  if (!text) {
    dropPopover(el)
    return
  }
  raisePopover(el)
  toastTimer = setTimeout(() => dropPopover(el), 3400)
}

function startBusy() {
  state.busy.count++
  raisePopover($('progress'))
}

function endBusy() {
  state.busy.count = Math.max(0, state.busy.count - 1)
  if (state.busy.count === 0) dropPopover($('progress'))
}

function dialogError(err) {
  const msg = err?.message || '操作未完成，请重试'
  if ($('panel').open && $('formError')) {
    $('formError').textContent = msg
    if ($('formInfo')) $('formInfo').textContent = ''
  } else {
    toast(msg)
  }
}

function syncDrawer(forceCollapsed = null) {
  if (!state.prefs) return
  const narrow = innerWidth <= 730
  const collapsed = forceCollapsed == null ? state.prefs.collapsed || narrow : forceCollapsed
  document.body.classList.toggle('collapsed', collapsed)
  const btn = $('collapseBtn')
  if (btn) btn.setAttribute('aria-expanded', String(!collapsed))
  $('scrim').hidden = state.ui.mini || collapsed || !narrow
}

function closeDrawerIfNarrow() {
  if (innerWidth <= 730 && !document.body.classList.contains('collapsed')) {
    syncDrawer(true)
  }
}

function closeDialog(el) {
  if (el === $('score')) {
    state.tokens.detail++
    if (state.busy.chainId) state.tokens.profile++
    state.detail = null
    state.errors.detail = ''
    state.busy.chainId = ''
  }
  if (el.open) el.close()
  el.classList.remove('logPanel')
  el.replaceChildren()
  if (el.id === 'panel' && state.prefs) {
    document.documentElement.dataset.scale = state.prefs.scale || 'auto'
  }
}

function closeScan() {
  if (!$('scanPane').open) return
  $('scanPane').close()
  command('cancel-login').catch(dialogError)
}

function closeAll() {
  closeResults()
  closeDrawerIfNarrow()
  closeScan()
  closeDialog($('panel'))
  closeDialog($('score'))
}

function openPanel(title, body, options = {}) {
  const { focusEl = null, logPanel = false } = options
  closeDrawerIfNarrow()
  closeScan()
  toast('')
  closeDialog($('panel'))
  const dlg = $('panel')
  if (logPanel) dlg.classList.add('logPanel')
  dlg.innerHTML =
    '<div class="dlgHead"><h2 id="panelTitle" tabindex="-1">' +
    esc(title) +
    '</h2>' +
    iconBtn('panelClose', '关闭', 'close') +
    '</div><div class="dialogBody">' +
    body +
    '<p class="formInfo" role="status" id="formInfo"></p><p class="formError" role="alert" id="formError"></p></div>'
  dlg.showModal()
  syncTopOverlays()
  const target = typeof focusEl === 'string' ? $(focusEl) : focusEl
  if (target) target.focus()
  else $('panelTitle')?.focus({ preventScroll: true })
}

function applyPrefs() {
  if (!state.prefs) return
  const dark = state.prefs.theme === 'system' ? autoTheme.matches : state.prefs.theme === 'dark'
  const resolved = dark ? 'dark' : 'light'
  if (document.documentElement.dataset.theme !== resolved) {
    document.documentElement.dataset.theme = resolved
    command(resolved).catch(dialogError)
  }
  const scale = state.prefs.scale || 'auto'
  document.documentElement.dataset.scale = scale
  syncDrawer()
  const themeBtn = $('theme')
  themeBtn.innerHTML = icon({ system: 'system', dark: 'moon', light: 'sun' }[state.prefs.theme])
  themeBtn.title = '主题 · ' + THEME_LABELS[state.prefs.theme] + '，点击切换'
  themeBtn.setAttribute('aria-label', themeBtn.title)
  $('alpha').value = state.prefs.opacity
  $('alphaValue').value = state.prefs.opacity + '%'
  if ($('selTheme') && document.activeElement !== $('selTheme')) {
    $('selTheme').value = state.prefs.theme
  }
  if ($('selScale') && document.activeElement !== $('selScale')) {
    $('selScale').value = scale
  }
}

function savePrefs(changes) {
  saveChain = saveChain
    .catch(() => {})
    .then(async () => {
      const next = await api('settings', { settings: { ...state.prefs, ...changes } })
      state.prefs = next
      applyPrefs()
    })
  return saveChain
}

async function cycleTheme() {
  const next = { system: 'light', light: 'dark', dark: 'system' }[state.prefs.theme]
  await savePrefs({ theme: next })
  toast('主题已切换为' + THEME_LABELS[next])
}

function setAccount(data) {
  Object.assign(state.account, {
    signedIn: Boolean(data.signedIn),
    name: data.name || '',
    notice: data.notice || '',
    indexIssue: data.indexIssue || '',
  })
  state.prefs = data.settings
  applyPrefs()
}

function resetView() {
  stopRowReads()
  state.tokens.profile++
  state.tokens.matches++
  state.tokens.detail++
  state.stack = []
  state.current = null
  state.matches = []
  state.detail = null
  state.scoreSort = { key: '', dir: 'desc' }
  state.page = 1
  state.mode = 'sport'
  state.pageEnd = false
  state.filter = { result: 'all', hero: '' }
  state.busy.list = false
  state.busy.chainId = ''
  state.errors = { profile: '', list: '', detail: '', retryProfile: null, retryList: null }
}

function renderLibrary() {
  const acctBtn = $('account')
  acctBtn.innerHTML = renderAccountButton(state.account)
  acctBtn.title = state.account.signedIn ? state.account.name || '我的战网' : '登录网易大神'
  acctBtn.setAttribute('aria-label', acctBtn.title)

  const libEl = $('library')
  const prevScroll = libEl.scrollTop
  libEl.innerHTML = renderLibraryView(state.lib, state.current?.player?.id || '', state.account.indexIssue)
  libEl.scrollTop = prevScroll

  if ($('quickList')) {
    $('quickList').innerHTML = renderQuickListView(state.lib, state.current?.player?.id || '')
  }
}

function renderMatches() {
  const host = $('matches')
  if (!host) return
  host.innerHTML = renderMatchesSection({
    matches: state.matches,
    mode: state.mode,
    page: state.page,
    pageEnd: state.pageEnd,
    listBusy: state.busy.list,
    listError: state.errors.list,
    filter: state.filter,
  })
}

function renderMini() {
  $('miniBody').innerHTML = renderMiniBody({
    account: state.account,
    current: state.current,
    mode: state.mode,
    listBusy: state.busy.list,
    favBusy: state.busy.fav,
  })
  $('miniHint').textContent = miniHintText({
    current: state.current,
    mode: state.mode,
    profileError: state.errors.profile,
    listError: state.errors.list,
    listBusy: state.busy.list,
  })
}

function renderPlayerHeaderOnly() {
  const header = $('playerHeader')
  if (!header || !state.current) return
  const activeAct = document.activeElement?.dataset?.act || ''
  header.innerHTML = renderPlayerHeader(state.current, state.busy.fav)
  if (activeAct) {
    header.querySelector('[data-act="' + activeAct + '"]')?.focus({ preventScroll: true })
  }
}

function renderAll() {
  $('main').innerHTML = renderMainView({
    account: state.account,
    current: state.current,
    stack: state.stack,
    profileError: state.errors.profile,
    favBusy: state.busy.fav,
  })
  renderMatches()
  renderMini()
  renderLibrary()
}

function focusParty(target) {
  const group = target?.closest?.('.identity')?.closest('tr')?.dataset.party
  for (const row of $('score').querySelectorAll('tr[data-party]')) {
    row.classList.toggle('partyFocus', Boolean(group) && row.dataset.party === group)
  }
}
$('score').addEventListener('mouseover', e => focusParty(e.target))
$('score').addEventListener('mouseleave', () => focusParty(null))
$('score').addEventListener('focusin', e => focusParty(e.target))
$('score').addEventListener('focusout', e => focusParty(e.relatedTarget))

function renderScore(sortButton = null) {
  if (!state.detail) return
  const dlg = $('score')
  const wasOpen = dlg.open
  const scroll = dlg.querySelector('.dialogBody')?.scrollTop || 0
  const sortIndex = sortButton ? [...dlg.querySelectorAll('.sortBtn')].indexOf(sortButton) : -1
  dlg.innerHTML = renderScoreDialog({
    info: state.detail,
    subjectId: state.current?.player?.id || '',
    sortState: state.scoreSort,
    chainBusyId: state.busy.chainId,
    detailError: state.errors.detail,
  })
  if (!wasOpen) {
    toast('')
    dlg.showModal()
    syncTopOverlays()
    $('scoreTitle')?.focus({ preventScroll: true })
  } else {
    dlg.querySelector('.dialogBody').scrollTop = scroll
    if (sortIndex >= 0) dlg.querySelectorAll('.sortBtn')[sortIndex]?.focus({ preventScroll: true })
  }
}

async function refreshLibrary() {
  state.lib = await api('library')
  renderLibrary()
}

async function checkExpired() {
  const data = await api('status')
  if (data.signedIn) return false
  setAccount(data)
  resetView()
  closeAll()
  renderAll()
  return true
}

function snapshotCurrentView() {
  return {
    current: state.current,
    mode: state.mode,
    page: state.page,
    matches: state.matches,
    detail: state.detail,
    scoreSort: { ...state.scoreSort },
    filter: { ...state.filter },
    scroll: $('main').scrollTop,
    pageEnd: state.pageEnd,
  }
}

async function loadPlayer(target, link = false, refresh = false) {
  if (!state.account.signedIn) {
    openLogin()
    return
  }
  const prev = link && state.current ? snapshotCurrentView() : null
  const token = ++state.tokens.profile
  const fromScore = link && $('score').open
  if (fromScore) {
    state.busy.chainId = target.id || ''
    state.errors.detail = ''
    renderScore()
  }
  startBusy()
  closeResults()
  try {
    const profile = await api('profile', { ...target, refresh })
    if (token !== state.tokens.profile) return
    const same = isSamePlayer(state.current, profile)
    if (same) {
      profile.recent = state.current.recent
      profile.recentMode = state.current.recentMode
    } else {
      if (prev) {
        state.stack.push(prev)
        if (state.stack.length > 20) state.stack.shift()
      } else {
        state.stack = []
      }
      state.matches = []
      state.page = 1
      state.mode = 'sport'
      state.pageEnd = false
      state.filter = { result: 'all', hero: '' }
    }
    state.busy.chainId = ''
    closeAll()
    state.current = profile
    state.scoreSort = { key: '', dir: 'desc' }
    state.errors.profile = ''
    state.errors.list = ''
    state.errors.detail = ''
    state.errors.retryProfile = null
    state.errors.retryList = null
    state.busy.list = true
    $('query').value = ''
    $('query').blur()
    renderAll()
    if (!same) $('main').scrollTop = 0
    await Promise.all([
      loadMatches(state.mode, state.page, refresh),
      refreshLibrary().catch(err => toast(err.message)),
    ])
  } catch (err) {
    if (token !== state.tokens.profile) return
    if (err.code === 422 && (await checkExpired())) return
    if ($('score').open && fromScore) {
      state.busy.chainId = ''
      state.errors.detail = err.message
      renderScore()
      return
    }
    state.errors.profile = err.message
    state.errors.retryProfile = () => loadPlayer(target, link, true)
    if (state.ui.mini) toast(err.message)
    renderAll()
  } finally {
    if (token === state.tokens.profile) state.busy.chainId = ''
    endBusy()
  }
}

function stopRowReads() {
  rowJob?.controller.abort()
  rowJob = null
}

function updateMatchRow(index, fields) {
  const m = state.matches[index]
  m.pending = false
  m.readFailed = !fields
  if (fields) {
    m.finalHit = fields.finalHit ?? m.finalHit
    m.partyNames = fields.partyNames
  }
  // Filters keep original indices. Do not replace the button or disturb keyboard focus.
  const button = $('matches')?.querySelector('button[data-index="' + index + '"]')
  if (button) button.innerHTML = renderMatchCells(m)
}

// The list endpoint omits final blows and parties. Read one row at a time off the UI path.
async function fillMatchRows(refresh = false) {
  if (rowJob || state.ui.mini || state.busy.list || !state.current) return
  const job = { controller: new AbortController() }
  const { signal } = job.controller
  const id = state.current.player.id
  rowJob = job
  let paused = false
  try {
    for (const [index, m] of state.matches.entries()) {
      if (!m.pending) continue
      let extra
      if (!paused) {
        job.item = m
        job.request = api('match-row', { id, match: m.id, refresh }, signal)
        try {
          extra = await job.request
        } catch (err) {
          if (signal.aborted) return
          if (err.code === 422 && (await checkExpired())) return
          paused = err.code === 429 || err.code === 503 || !err.code
        }
      }
      if (signal.aborted) return
      if (m.pending) updateMatchRow(index, extra)
    }
  } finally {
    if (rowJob === job) rowJob = null
  }
}

async function loadMatches(nextMode, nextPage, refresh = false) {
  if (!state.current) return
  stopRowReads()
  // A detail belongs to one list. Do not let a late reply cover another page.
  state.tokens.detail++
  const token = ++state.tokens.matches
  const ownerId = state.current.player.id
  state.busy.list = true
  state.errors.list = ''
  renderMatches()
  renderMini()
  startBusy()
  try {
    const data = await api('matches', { id: ownerId, mode: nextMode, page: nextPage, refresh })
    if (token !== state.tokens.matches || state.current?.player?.id !== ownerId) return
    if (nextPage > 1 && !data.length) {
      state.pageEnd = true
      toast('已经是最后一页')
      return
    }
    if (nextMode !== state.mode || nextPage !== state.page) {
      state.filter = { result: 'all', hero: '' }
    }
    for (const m of data) m.pending = Boolean(m.id)
    state.matches = data
    state.mode = nextMode
    state.page = nextPage
    state.pageEnd = false
    state.errors.retryList = null
    if (state.page === 1) {
      state.current.recent = data.slice(0, 5)
      state.current.recentMode = state.mode
    }
  } catch (err) {
    if (token !== state.tokens.matches) return
    if (err.code === 422 && (await checkExpired())) return
    state.errors.list = err.message
    state.errors.retryList = () => loadMatches(nextMode, nextPage, true)
  } finally {
    endBusy()
    if (token === state.tokens.matches) {
      state.busy.list = false
      renderMatches()
      renderMini()
      fillMatchRows(refresh).catch(dialogError)
    }
  }
}

async function showDetail(index) {
  const m = state.matches[index]
  if (!m || !state.current || state.busy.list) return
  const token = ++state.tokens.detail
  const ownerId = state.current.player.id
  startBusy()
  try {
    if (rowJob?.item === m) {
      await rowJob.request.catch(() => {})
      if (token !== state.tokens.detail || state.ui.mini) return
    }
    const info = await api('detail', { id: ownerId, match: m.id })
    if (token !== state.tokens.detail || state.current?.player?.id !== ownerId || state.ui.mini) return
    const roster = [...(info.team || []), ...(info.enemy || [])]
    const subject = roster.find(v => v.id && v.id === ownerId)
    if (subject) updateMatchRow(index, { finalHit: subject.finalHit, partyNames: partyNames(subject, roster) })
    state.detail = info
    state.scoreSort = { key: '', dir: 'desc' }
    state.errors.detail = ''
    state.busy.chainId = ''
    renderScore()
  } catch (err) {
    if (token === state.tokens.detail && !(err.code === 422 && (await checkExpired()))) {
      toast(err.message)
    }
  } finally {
    endBusy()
  }
}

function restoreFromStack(depth) {
  if (!state.stack.length) return
  stopRowReads()
  const targetIndex = depth == null ? state.stack.length - 1 : Math.max(0, Math.min(depth, state.stack.length - 1))
  const prev = state.stack[targetIndex]
  state.stack.length = targetIndex
  state.tokens.profile++
  state.tokens.matches++
  state.tokens.detail++
  state.current = prev.current
  state.mode = prev.mode
  state.page = prev.page
  state.matches = prev.matches
  state.detail = prev.detail
  state.scoreSort = prev.scoreSort || { key: '', dir: 'desc' }
  state.filter = prev.filter || { result: 'all', hero: '' }
  state.pageEnd = prev.pageEnd
  state.errors = { profile: '', list: '', detail: '', retryProfile: null, retryList: null }
  state.busy.list = false
  state.busy.chainId = ''
  renderAll()
  $('main').scrollTop = prev.scroll
  fillMatchRows().catch(dialogError)
  if (state.detail) renderScore()
}

function scanStatus(stage) {
  const statusEl = $('scanStatus')
  statusEl.textContent = SCAN_MESSAGES[stage] || SCAN_MESSAGES.waiting
  statusEl.classList.toggle('scanWarning', SCAN_WARNING_STAGES.has(stage))
  const hideBtns = SCAN_BUSY_STAGES.has(stage)
  $('newQR').hidden = hideBtns
  $('readRoles').hidden = hideBtns
}

function openLogin(manual = false) {
  if (state.ui.mini) {
    command('main')
      .then(() => {
        state.ui.mini = false
        openLogin(manual)
      })
      .catch(dialogError)
    return
  }
  if (!manual) {
    if ($('scanPane').open) return
    closeAll()
    toast('')
    scanStatus('waiting')
    $('scanPane').showModal()
    syncTopOverlays()
    $('scanTitle')?.focus({ preventScroll: true })
    command('login').catch(err => {
      closeScan()
      toast(err.message)
    })
    return
  }
  openPanel(state.account.signedIn ? '更新登录' : '登录网易大神', renderManualLoginBody(), { focusEl: 'role' })
}

function openSettings() {
  openPanel('账号与设置', renderSettingsBody(state.account, state.prefs, state.ui.hotkeyIssue))
}

function openConfirm(title, text, act, caption) {
  openPanel(title, renderConfirmBody(text, act, caption))
}

function openNote() {
  if (!state.current) return
  openPanel('玩家备注', renderNoteBody(state.current.player), { focusEl: 'note' })
  $('note')?.select()
}

async function annotate(note, favorite, closeNotePanel = false) {
  if (!state.current || state.busy.fav) return
  const id = state.current.player.id
  state.busy.fav = true
  if (!closeNotePanel) {
    renderPlayerHeaderOnly()
    renderMini()
  }
  try {
    state.lib = await api('annotate', { id, note, favorite })
    const cleanNote = note.trim()
    if (state.current?.player.id === id) {
      Object.assign(state.current.player, { note: cleanNote, favorite })
    }
    for (const item of state.stack) {
      if (item.current.player.id === id) {
        Object.assign(item.current.player, { note: cleanNote, favorite })
      }
    }
    if (closeNotePanel) closeDialog($('panel'))
  } finally {
    state.busy.fav = false
    renderPlayerHeaderOnly()
    renderMini()
    renderLibrary()
  }
}

async function afterLogin(data) {
  closeAll()
  resetView()
  setAccount(data)
  await refreshLibrary()
  renderAll()
  await loadPlayer({ self: true })
}

function renderLogs() {
  if (!$('logRows')) return
  const { filterHtml, infoText, rowsHtml } = renderLogsContent(state.ui.journal, state.ui.logFilter)
  $('logFilter').innerHTML = filterHtml
  $('logInfo').textContent = infoText
  $('logRows').innerHTML = rowsHtml
}

async function refreshLogs() {
  state.ui.journal = await api('logs')
  renderLogs()
}

async function openLogs() {
  state.ui.logFilter = 'current'
  openPanel('诊断日志', renderLogsShell(), { logPanel: true })
  await refreshLogs()
}

function closeResults() {
  clearTimeout(lookupTimer)
  state.tokens.suggest++
  state.ui.candidates = []
  state.ui.selected = -1
  $('results').hidden = true
  $('query').setAttribute('aria-expanded', 'false')
  $('query').removeAttribute('aria-activedescendant')
}

async function chooseCandidate(p) {
  closeResults()
  if (!p) return
  if (!state.account.signedIn) {
    $('query').value = p.name
    openLogin()
    return
  }
  await loadPlayer(p.id ? { id: p.id } : { name: p.name })
}

async function lookup(submit = false) {
  clearTimeout(lookupTimer)
  const seq = ++state.tokens.suggest
  const q = $('query').value
  let rows
  try {
    rows = await api('suggest', { name: q })
  } catch (err) {
    if (seq === state.tokens.suggest) {
      closeResults()
      if (submit) toast(err.message)
    }
    return
  }
  if (seq !== state.tokens.suggest) return
  if (submit && q.trim() && rows.length === 1) return chooseCandidate(rows[0])
  if (!rows.length && !q.trim()) {
    closeResults()
    return
  }
  state.ui.candidates = rows
  state.ui.selected = -1
  $('results').innerHTML = renderCandidates(rows)
  $('results').hidden = false
  $('query').setAttribute('aria-expanded', 'true')
  $('query').removeAttribute('aria-activedescendant')
}

function scheduleLookup() {
  closeResults()
  lookupTimer = setTimeout(() => lookup().catch(dialogError), 160)
}

async function submitForm(e) {
  e.preventDefault()
  const form = e.target
  if (form.id === 'search') {
    if (state.ui.composing) return
    if (state.ui.selected >= 0 && state.ui.candidates[state.ui.selected]) {
      return chooseCandidate(state.ui.candidates[state.ui.selected])
    }
    const text = $('query').value.trim()
    if (!text) {
      $('query').focus()
      return lookup()
    }
    return lookup(true)
  }
  const submit = form.querySelector('button[type=submit]') || form.querySelector('button')
  if (!submit || submit.disabled) return
  submit.disabled = true
  if ($('formError')) $('formError').textContent = ''
  if ($('formInfo')) $('formInfo').textContent = ''
  try {
    if (form.id === 'noteForm') {
      await annotate($('note').value, state.current.player.favorite, true)
    } else if (form.id === 'settingsForm') {
      await savePrefs({
        theme: $('selTheme').value,
        scale: $('selScale')?.value || state.prefs.scale || 'auto',
        mainKey: $('keyMain').value.trim(),
        miniKey: $('keyMini').value.trim(),
        exitOnClose: $('exitOnClose').checked,
      })
      closeDialog($('panel'))
      toast('已保存设置')
    } else if (form.id === 'authForm') {
      if (state.busy.auth) return
      state.busy.auth = true
      submit.textContent = '正在验证…'
      const payload = { role: $('role').value.trim(), token: $('token').value.trim() }
      $('token').value = ''
      await afterLogin(await api('login', payload))
    }
  } finally {
    submit.disabled = false
    if (form.id === 'authForm') {
      submit.textContent = '验证并登录'
      state.busy.auth = false
    }
  }
}

async function handleAction(el) {
  const { act, id, index } = el.dataset
  switch (act) {
    case 'focus':
      $('query').focus()
      $('query').select()
      break
    case 'collapse':
      if (innerWidth <= 730) {
        syncDrawer(!document.body.classList.contains('collapsed'))
      } else {
        await savePrefs({ collapsed: !state.prefs.collapsed })
      }
      break
    case 'main':
    case 'mini':
    case 'pin':
    case 'hide':
    case 'minimize':
    case 'maximize':
    case 'close':
    case 'exit':
      await command(act)
      break
    case 'theme':
      await cycleTheme()
      break
    case 'settings':
      openSettings()
      break
    case 'logs':
      await openLogs()
      break
    case 'filterLog':
      state.ui.logFilter = el.dataset.filter
      renderLogs()
      break
    case 'reloadLogs':
      await refreshLogs()
      break
    case 'clearLogs':
      openConfirm('清空诊断日志', '清除当前日志和上一份归档。已导出的报告会保留。', 'confirmClearLogs', '清空日志')
      break
    case 'confirmClearLogs':
      await api('logs-clear', { confirm: true })
      await openLogs()
      break
    case 'exportLogs': {
      const { path } = await api('logs-export')
      const box = $('logExport')
      if (box) {
        box.hidden = false
        box.textContent = '已导出　' + path
      }
      break
    }
    case 'copyLogs': {
      const rows = filterLogs(state.ui.journal.entries || [], state.ui.journal.session, state.ui.logFilter)
      const text = rows.slice(0, 30).map(formatLogLine).join('\n') || '暂无诊断记录'
      let copied = false
      try {
        await navigator.clipboard.writeText(text)
        copied = true
      } catch {}
      const box = $('logExport')
      if (box) {
        box.textContent = copied ? '已复制当前筛选中的最近 30 条以内记录' : text
        box.hidden = false
      } else if (copied) {
        toast('已复制诊断摘要')
      }
      break
    }
    case 'account':
      closeDrawerIfNarrow()
      if (state.account.signedIn) await loadPlayer({ self: true })
      else openLogin()
      break
    case 'loginPanel':
    case 'login':
      openLogin()
      break
    case 'manual':
      openLogin(true)
      break
    case 'scanClose':
      closeScan()
      break
    case 'qr-refresh':
    case 'check-roles':
      el.disabled = true
      try {
        await command(act)
      } catch (err) {
        $('scanStatus').textContent = err.message
      } finally {
        setTimeout(() => {
          el.disabled = false
        }, 1500)
      }
      break
    case 'logout':
      openConfirm('退出登录', '将删除本机战绩授权。收藏、备注和查询记录会保留。', 'logoutYes', '退出登录')
      break
    case 'logoutYes':
      setAccount(await api('logout'))
      resetView()
      closeAll()
      renderAll()
      toast('已退出登录')
      break
    case 'check':
      el.disabled = true
      el.textContent = '验证中…'
      if ($('formError')) $('formError').textContent = ''
      if ($('formInfo')) $('formInfo').textContent = ''
      try {
        setAccount(await api('check'))
        renderLibrary()
        if ($('panel').open && $('formInfo')) $('formInfo').textContent = '登录状态有效'
        else toast('登录状态有效')
      } catch (err) {
        if (err.code === 422 && (await checkExpired())) return
        throw err
      } finally {
        el.disabled = false
        el.textContent = '验证登录'
      }
      break
    case 'quick':
      openPanel('收藏与历史', '<div id="quickList">' + renderQuickListView(state.lib, state.current?.player?.id || '') + '</div>')
      break
    case 'candidate':
      await chooseCandidate(state.ui.candidates[Number(index)])
      break
    case 'player':
      closeDialog($('panel'))
      closeDrawerIfNarrow()
      await loadPlayer({ id })
      break
    case 'chain':
      await loadPlayer({ id }, true)
      break
    case 'back':
      restoreFromStack()
      break
    case 'jump':
      restoreFromStack(Number(el.dataset.depth))
      break
    case 'favorite':
      if (state.current) await annotate(state.current.player.note, !state.current.player.favorite, false)
      break
    case 'note':
      openNote()
      break
    case 'forget':
      state.lib = await api('history', { id })
      renderLibrary()
      break
    case 'clearHistory':
      openConfirm('清空最近查询', '只清空最近查询列表，保留收藏、备注和本地玩家索引。', 'historyYes', '清空最近查询')
      break
    case 'historyYes':
      state.lib = await api('history')
      closeDialog($('panel'))
      renderLibrary()
      break
    case 'purge':
      openConfirm('清空本地玩家记录', '删除全部收藏、备注、查询历史和同局索引。此操作无法撤销。', 'purgeYes', '全部清空')
      break
    case 'purgeYes':
      state.lib = await api('clear', { confirm: true })
      resetView()
      closeAll()
      renderAll()
      break
    case 'copy': {
      if (!state.current) break
      const summary = copySummaryText(state.current)
      try {
        await navigator.clipboard.writeText(summary)
        toast('已复制战绩摘要')
      } catch {
        openPanel('战绩摘要', '<p class="copyFallback">' + esc(summary) + '</p>')
      }
      break
    }
    case 'refresh':
      if (state.current) await loadPlayer({ id: state.current.player.id }, false, true)
      break
    case 'mode':
      if (el.dataset.mode && el.dataset.mode !== state.mode) {
        await loadMatches(el.dataset.mode, 1)
      }
      break
    case 'matchResult':
      state.filter.result = el.dataset.val || 'all'
      renderMatches()
      break
    case 'clearMatchFilter':
      state.filter = { result: 'all', hero: '' }
      renderMatches()
      break
    case 'sortScore': {
      const nextKey = el.dataset.sort || ''
      if (state.scoreSort.key === nextKey) {
        state.scoreSort = state.scoreSort.dir === 'desc' ? { key: nextKey, dir: 'asc' } : { key: '', dir: 'desc' }
      } else {
        state.scoreSort = { key: nextKey, dir: 'desc' }
      }
      renderScore(el)
      break
    }
    case 'next':
      await loadMatches(state.mode, state.page + 1)
      break
    case 'prev':
      await loadMatches(state.mode, state.page - 1)
      break
    case 'detail':
      await showDetail(Number(index))
      break
    case 'retry':
      if (state.errors.retryProfile) await state.errors.retryProfile()
      break
    case 'retryList':
      if (state.errors.retryList) await state.errors.retryList()
      break
    case 'scoreClose':
      closeDialog($('score'))
      break
    case 'panelClose':
      closeDialog($('panel'))
      break
  }
}

function isOutsideRect(el, e) {
  const r = el.getBoundingClientRect()
  return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom
}

// Route edge gestures to Windows so sizing respects the OS and monitor scale.
$('edges').innerHTML = ['nw', 'n', 'ne', 'w', '', 'e', 'sw', 's', 'se']
  .map(d => (d ? '<i data-edge="' + d + '"></i>' : '<span></span>'))
  .join('')

$('scanPane').addEventListener('cancel', e => {
  e.preventDefault()
  closeScan()
})

for (const id of ['panel', 'score']) {
  const el = $(id)
  el.addEventListener('cancel', e => {
    e.preventDefault()
    closeDialog(el)
  })
  el.addEventListener('mousedown', e => {
    backdropDownTarget = e.target === el && isOutsideRect(el, e) ? el : null
  })
  el.addEventListener('click', e => {
    const matched = backdropDownTarget === el && e.target === el && isOutsideRect(el, e)
    backdropDownTarget = null
    if (matched) closeDialog(el)
  })
}

$('scrim').addEventListener('click', () => closeDrawerIfNarrow())

$('query').addEventListener('compositionstart', () => {
  state.ui.composing = true
  closeResults()
})
$('query').addEventListener('compositionend', () => {
  state.ui.composing = false
  scheduleLookup()
})
$('query').addEventListener('input', e => {
  if (e.isComposing || state.ui.composing) {
    closeResults()
    return
  }
  scheduleLookup()
})
$('query').addEventListener('focus', () => lookup().catch(dialogError))
$('query').addEventListener('keydown', e => {
  if (e.key === 'Enter' && (e.isComposing || state.ui.composing)) {
    e.preventDefault()
    return
  }
  if (e.key === 'Escape') {
    closeResults()
    $('query').blur()
    return
  }
  if (!['ArrowDown', 'ArrowUp'].includes(e.key) || !state.ui.candidates.length || e.isComposing || state.ui.composing) {
    return
  }
  e.preventDefault()
  const len = state.ui.candidates.length
  const step = e.key === 'ArrowUp' ? (state.ui.selected < 0 ? 0 : -1) : 1
  state.ui.selected = (state.ui.selected + step + len) % len
  for (const [i, btn] of [...$('results').children].entries()) {
    const active = i === state.ui.selected
    btn.classList.toggle('selected', active)
    btn.setAttribute('aria-selected', String(active))
    if (active) {
      $('query').setAttribute('aria-activedescendant', btn.id)
      btn.scrollIntoView({ block: 'nearest' })
    }
  }
})

document.addEventListener('submit', e => submitForm(e).catch(dialogError))
document.addEventListener('change', e => {
  if (e.target.id === 'heroFilter') {
    state.filter.hero = e.target.value
    renderMatches()
  }
  if (e.target.id === 'selScale') {
    document.documentElement.dataset.scale = e.target.value || 'auto'
  }
})
document.addEventListener('click', e => {
  const el = e.target.closest('button[data-act]')
  if (el && !el.disabled) handleAction(el).catch(dialogError)
})
document.addEventListener('mousedown', e => {
  if (!e.target.closest('#search')) closeResults()
  if (e.button !== 0) return
  let act = e.target.dataset.edge || e.target.closest('#drag,#resize')?.id
  if (!state.ui.mini && e.target.closest('#bar,.dlgHead,.scanHead') && !e.target.closest('button,#search')) {
    // Windows captures mouse-up during a move, so handle the second press here.
    act = e.detail === 2 ? 'maximize' : 'drag'
  }
  if (act) {
    e.preventDefault()
    command(act).catch(dialogError)
  }
})
document.addEventListener('keydown', e => {
  if (e.isComposing || state.ui.composing) return
  const hasDialog = Boolean(document.querySelector('dialog[open]'))
  if (e.ctrlKey && e.key.toLowerCase() === 'k' && !hasDialog) {
    e.preventDefault()
    $('query').focus()
    $('query').select()
    return
  }
  if (e.altKey && e.key === 'ArrowLeft' && !hasDialog && !state.ui.mini && state.stack.length) {
    e.preventDefault()
    restoreFromStack()
    return
  }
  if (e.key === 'Escape' && !hasDialog && e.target.id !== 'query') {
    if (!$('scrim').hidden) {
      closeDrawerIfNarrow()
    } else if (state.ui.mini) {
      command('hide').catch(dialogError)
    } else if (state.stack.length) {
      restoreFromStack()
    }
  }
})
document.addEventListener(
  'error',
  e => {
    if (e.target.tagName === 'IMG') e.target.remove()
  },
  true
)

$('alpha').oninput = () => {
  $('alphaValue').value = $('alpha').value + '%'
}
$('alpha').onchange = () => savePrefs({ opacity: Number($('alpha').value) }).catch(dialogError)
autoTheme.addEventListener('change', () => {
  if (state.prefs) applyPrefs()
})
addEventListener('resize', () => {
  if (state.prefs && !state.ui.mini) syncDrawer()
})

addEventListener('desktop', e => {
  const info = e.detail
  if (info.kind === 'view') {
    if (state.ui.mini !== info.mini) {
      closeAll()
      toast('')
    }
    state.ui.mini = Boolean(info.mini)
    if (state.ui.mini) stopRowReads()
    else fillMatchRows().catch(dialogError)
    state.ui.pin = Boolean(info.pin)
    state.ui.maximized = Boolean(info.maximized)
    state.ui.hotkeyIssue = info.hotkeyIssue || ''
    document.body.classList.toggle('mini', state.ui.mini)
    document.body.classList.toggle('maximized', state.ui.maximized)
    $('maximize').innerHTML = icon(state.ui.maximized ? 'restore' : 'maximize')
    $('maximize').title = state.ui.maximized ? '还原' : '最大化'
    $('maximize').setAttribute('aria-label', $('maximize').title)
    $('query').placeholder = state.ui.mini ? '战网名#编号 / 本地昵称' : '战网名#编号，或搜索本地昵称、备注'
    $('pin').setAttribute('aria-pressed', String(state.ui.pin))
    $('pin').title = state.ui.pin ? '取消主窗口置顶' : '主窗口置顶'
    $('pin').setAttribute('aria-label', $('pin').title)
    syncDrawer()
    renderMini()
  }
  if (info.kind === 'settings') openSettings()
  if (info.kind === 'open-login') openLogin()
  if (info.kind === 'login-status') scanStatus(info.message)
  if (info.kind === 'login-error') {
    closeScan()
    state.errors.profile = info.message
    state.errors.retryProfile = () => openLogin()
    renderAll()
    toast(info.message)
  }
  if (info.kind === 'theme') cycleTheme().catch(dialogError)
  if (info.kind === 'signed-in') api('status').then(afterLogin).catch(dialogError)
  if (info.kind === 'warn' || info.kind === 'cancel') toast(info.message)
})

async function init() {
  const [data, library] = await Promise.all([api('status'), api('library')])
  state.lib = library
  setAccount(data)
  renderAll()
  await command('ready')
  if (state.account.signedIn) await loadPlayer({ self: true })
}

init().catch(() => {
  $('fatal').hidden = false
})
