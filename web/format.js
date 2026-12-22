// Pure domain formatting, stat aggregation, sorting, filtering and log helpers.
// Zero DOM dependencies so every calculation can be unit-tested directly in Node.

export const ROLE_KEYS = ['tank', 'dps', 'healer']
export const ROLE_LABELS = { tank: '重装', dps: '输出', healer: '支援' }
export const THEME_LABELS = { system: '跟随系统', light: '浅色', dark: '深色' }
export const SCALE_LABELS = { auto: '自动适配', compact: '紧凑（小屏）', standard: '标准（100%）', large: '舒适（高分屏）' }
export const MODES = { sport: '竞技', leisure: '休闲' }

export const SCAN_MESSAGES = {
  waiting: '正在加载官网登录页…',
  'sign-in': '等待官网显示登录码，请勿扫描下载码。',
  'qr-ready': '用大神 App 首页右上角的扫一扫，扫描登录框内的大码。',
  'qr-missing': '未检测到有效登录码，请刷新或选官网短信登录。',
  'qr-blocked': '登录码被遮挡，请在官网刷新二维码或切换短信登录。',
  'qr-scanned': '官网已收到扫码，请在手机上确认登录。',
  'qr-stalled': '仍未收到登录确认，请刷新二维码或使用官网短信登录。',
  'qr-rejected': '官网登录异常，请按页面提示操作或刷新。',
  'qr-expired': '二维码已过期，请刷新后重新扫码。',
  authorizing: '正在联系网易大神…',
  choose: '请选择已绑定的战网角色。',
  approved: '正在验证战绩权限…',
  retry: '获取角色失败，请确认官网已登录并重试。',
  unbound: '请先在网易大神 App 绑定战网角色。',
  unavailable: '授权组件暂时不可用，请切换手动凭据。',
}

export const SCAN_WARNING_STAGES = new Set([
  'qr-missing', 'qr-blocked', 'qr-stalled', 'qr-expired', 'qr-rejected', 'retry', 'unavailable',
])
export const SCAN_BUSY_STAGES = new Set(['choose', 'authorizing', 'approved'])

export const LOG_NAMES = {
  'qr-blocked': '登录码被遮挡',
  website: '网易大神官网',
  'web-account': '官网账号服务',
  'web-passport': '网易通行证',
  'web-qr': '官网二维码服务',
  'web-poll': '官网扫码状态查询',
  'web-permission': '官网授权服务',
  startup: '启动程序',
  index: '玩家索引',
  window: '打开主窗口',
  ready: '界面就绪',
  dictionary: '英雄与地图字典',
  'login-panel': '打开扫码面板',
  'login-cancelled': '关闭扫码面板',
  'login-timeout': '登录等待超时',
  waiting: '加载登录页面',
  'sign-in': '等待官网登录',
  'qr-ready': '登录码已加载',
  'qr-expired': '登录码已过期',
  'qr-refresh': '刷新登录码',
  'qr-missing': '未检测到登录码',
  'qr-scanned': '官网收到扫码',
  'qr-rejected': '官网提示异常',
  'qr-stalled': '官网仍未确认',
  'page-loaded': '官网加载',
  'page-failed': '官网加载失败',
  'website-confirmed': '官网已确认',
  'check-roles': '手动检查角色',
  roles: '读取绑定角色',
  choose: '等待选择战网角色',
  unbound: '未绑定战网',
  authorize: '请求战绩授权',
  authorizing: '等待授权服务',
  approved: '获取战绩授权',
  retry: '请重新检查角色',
  unavailable: '登录组件不可用',
  validate: '验证本人战绩',
  manual: '手动凭据格式',
  'signed-in': '保存登录状态',
  check: '检查账号',
  logout: '退出登录',
  search: '查找战网玩家',
  card: '读取资料卡',
  summary: '本赛季统计',
  matches: '对局列表',
  detail: '单局详情',
  profile: '玩家资料完成',
  hotkey: '注册热键',
  settings: '保存设置',
  mini: '切到小窗',
  main: '切到主窗',
  'clear-history': '清除历史',
  diagnostics: '诊断记录',
  'app-hidden': '隐藏到托盘',
  shutdown: '退出程序',
  'session-lost': '凭据已失效',
}

export const LOG_LABELS = {
  ok: '成功',
  waiting: '等待中',
  warning: '需检查',
  failed: '失败',
  denied: '权限不足',
  activity: '游戏活跃不足',
  expired: '已过期',
  offline: '网络异常',
  timeout: '超时',
  busy: '限流',
  invalid: '输入异常',
  empty: '空结果',
  cancelled: '取消',
  cached: '缓存',
  blocked: '受限',
  partial: '部分成功',
  stale: '过期响应',
  retry: '重试',
  format: '格式变化',
  unavailable: '不可用',
}

export const LOG_GROUPS = {
  current: '本次启动',
  all: '全部',
  issue: '异常',
  login: '登录',
  stats: '战绩',
}

const RANK_TIERS = {
  青铜: 'bronze',
  白银: 'silver',
  黄金: 'gold',
  白金: 'platinum',
  翡翠: 'emerald',
  钻石: 'diamond',
  大师: 'master',
  宗师: 'grandmaster',
  英杰: 'champion',
}

const AVATAR_ORIGIN = /^https:\/\/(ld5picproxy\.ds\.163\.com|img\.166\.net|d15f34w2p8l1cc\.cloudfront\.net)\//
const NON_ISSUE_RESULTS = new Set(['ok', 'waiting', 'cached', 'cancelled', 'empty'])
const STATS_STEPS = new Set(['search', 'card', 'summary', 'matches', 'detail', 'profile', 'dictionary'])
const LOGIN_STEP_RE = /^(qr-|login-|page-|sign-|check-|web|waiting|roles|choose|unbound|authorize|authorizing|approved|retry|unavailable|validate|manual|signed-in|logout|session-lost|check$)/

export function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, ch => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  }[ch]))
}

export function dash(value) {
  return value === '' || value == null ? '—' : esc(value)
}

export function parseNum(value) {
  if (value === '' || value == null) return null
  const text = typeof value === 'string' ? value.trim().replace(/%$/, '') : value
  if (text === '') return null
  const n = Number(text)
  return Number.isFinite(n) ? n : null
}

export function fmtInt(value) {
  const n = parseNum(value)
  return n == null ? '—' : Math.round(n).toLocaleString('zh-CN')
}

export function fmtPct(value) {
  const n = parseNum(value)
  return n == null ? '—' : Number(n.toFixed(1)) + '%'
}

export function fmtDuration(seconds) {
  const n = parseNum(seconds)
  if (n == null || n < 0) return ''
  const total = Math.round(n)
  return Math.floor(total / 60) + '′' + String(total % 60).padStart(2, '0') + '″'
}

export function fmtDate(ts) {
  if (!ts) return '—'
  const n = Number(ts)
  const d = Number.isFinite(n) ? new Date(n < 1e11 ? n * 1000 : n) : new Date(String(ts))
  if (Number.isNaN(d.getTime())) return '—'
  const pad = x => String(x).padStart(2, '0')
  return pad(d.getMonth() + 1) + '/' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes())
}

export function splitTag(name) {
  const s = String(name ?? '')
  const i = s.lastIndexOf('#')
  return i < 0 ? { base: s, tag: '' } : { base: s.slice(0, i), tag: s.slice(i) }
}

export function avatarUrl(url) {
  return typeof url === 'string' && AVATAR_ORIGIN.test(url) ? url : ''
}

export function rankTier(rankText) {
  const head = String(rankText ?? '').trim().split(/\s+/)[0]
  return RANK_TIERS[head] || 'unranked'
}

export function winTone(winValue) {
  const n = parseNum(winValue)
  if (n == null) return ''
  if (n >= 55) return 'high'
  if (n <= 45) return 'low'
  return 'mid'
}

export function fmtScore(m) {
  return m && m.home !== '' && m.home != null && m.away !== '' && m.away != null
    ? dash(m.home) + ' : ' + dash(m.away)
    : '—'
}

export function fmtKda(m) {
  return [m?.kill, m?.assist, m?.death].map(dash).join(' / ')
}

export function kdaRatio(kill, assist, death) {
  const k = parseNum(kill)
  const a = parseNum(assist)
  const d = parseNum(death)
  if (k == null || a == null || d == null) return null
  return (k + a) / Math.max(d, 1)
}

export function isSamePlayer(current, nextProfile) {
  return Boolean(current?.player?.id && nextProfile?.player?.id && current.player.id === nextProfile.player.id)
}

export function clampPct(value, max) {
  const n = parseNum(value)
  if (n == null || n <= 0 || !max || max <= 0) return 0
  return Math.max(0, Math.min(100, Math.round((n / max) * 100)))
}

export function primaryRoleKey(roles = []) {
  let bestKey = ''
  let bestGames = 0
  for (const r of roles) {
    const g = parseNum(r?.games) || 0
    if (g > bestGames && r?.key) {
      bestGames = g
      bestKey = r.key
    }
  }
  return bestKey
}

export function summarizeMatches(rows = []) {
  let wins = 0
  let losses = 0
  let draws = 0
  let killSum = 0
  let assistSum = 0
  let deathSum = 0
  let kdaCount = 0
  const heroCounts = new Map()

  for (const m of rows) {
    if (!m) continue
    if (m.result === '胜') wins++
    else if (m.result === '负') losses++
    else if (m.result === '平') draws++
    const k = parseNum(m.kill)
    const a = parseNum(m.assist)
    const d = parseNum(m.death)
    if (k != null && a != null && d != null) {
      killSum += k
      assistSum += a
      deathSum += d
      kdaCount++
    }
    if (m.hero) heroCounts.set(m.hero, (heroCounts.get(m.hero) || 0) + 1)
  }

  let streakType = ''
  let streakCount = 0
  for (const m of rows) {
    if (m?.result !== '胜' && m?.result !== '负') break
    if (!streakType) streakType = m.result
    if (m.result === streakType) streakCount++
    else break
  }

  const heroes = [...heroCounts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], 'zh-CN'))
    .map(([name, count]) => ({ name, count }))

  const played = wins + losses + draws
  return {
    total: rows.length,
    played,
    wins,
    losses,
    draws,
    winRate: played ? Math.round((wins / played) * 100) : null,
    streakType,
    streakCount,
    avgKda: kdaCount ? ((killSum + assistSum) / Math.max(deathSum, 1)).toFixed(2) : null,
    heroes,
  }
}

export function filterMatches(rows = [], filter = {}) {
  const result = filter?.result || 'all'
  const hero = filter?.hero || ''
  const out = []
  for (let i = 0; i < rows.length; i++) {
    const item = rows[i]
    if (!item) continue
    if (result !== 'all' && item.result !== result) continue
    if (hero && item.hero !== hero) continue
    out.push({ item, index: i })
  }
  return out
}

export function partyNames(player, roster) {
  return roster.filter(v => v.name && player.partyWith?.includes(v.id)).map(v => v.name)
}

export const DETAIL_METRICS = [
  { key: 'finalHit', label: '最后一击' },
  { key: 'damage', label: '伤害' },
  { key: 'heal', label: '治疗' },
  { key: 'resist', label: '抵挡' },
  { key: 'taken', label: '承伤' },
  { key: 'received', label: '受疗' },
]

export function analyzeDetail(info) {
  const team = Array.isArray(info?.team) ? info.team : []
  const enemy = Array.isArray(info?.enemy) ? info.enemy : []
  const sumTeam = list => {
    const totals = {}
    for (const key of ['kill', 'assist', 'death', 'finalHit', 'damage', 'heal', 'resist']) {
      const values = list.map(p => parseNum(p?.[key]))
      totals[key] = values.length && !values.includes(null) ? values.reduce((sum, n) => sum + n, 0) : null
    }
    return totals
  }
  const all = [...team, ...enemy]
  const peaks = {}
  const uniquePeaks = {}
  for (const { key } of DETAIL_METRICS) {
    const values = all.map(p => parseNum(p?.[key]))
    const max = Math.max(0, ...values.filter(n => n != null))
    peaks[key] = max
    const ties = values.filter(n => n === max).length
    // Partial columns can scale their bars, but cannot establish a match-wide record.
    uniquePeaks[key] = values.length > 1 && !values.includes(null) && ties === 1 ? max : 0
  }
  return {
    totals: { team: sumTeam(team), enemy: sumTeam(enemy) },
    peaks,
    uniquePeaks,
  }
}

export function sortParticipants(list = [], key = '', dir = 'desc') {
  if (!key) return list
  const factor = dir === 'asc' ? 1 : -1
  const metricOf = p => {
    if (key === 'kda') return kdaRatio(p?.kill, p?.assist, p?.death)
    return parseNum(p?.[key])
  }
  return list
    .map((item, idx) => ({ item, idx, val: metricOf(item) }))
    .sort((a, b) => {
      if (a.val == null && b.val == null) return a.idx - b.idx
      if (a.val == null) return 1
      if (b.val == null) return -1
      if (a.val === b.val) return a.idx - b.idx
      return (a.val - b.val) * factor
    })
    .map(x => x.item)
}

export function copySummaryText(profile) {
  const roles = Array.isArray(profile?.roles) ? profile.roles : []
  return (
    profile.player.name +
    ' · 国服竞技\n' +
    ROLE_KEYS.map(k => ROLE_LABELS[k] + ' ' + (roles.find(r => r.key === k)?.current || '未定级')).join('  /  ') +
    '\n胜率 ' +
    fmtPct(profile.win) +
    ' · ' +
    fmtInt(profile.games) +
    ' 场'
  )
}

export function isLogIssue(row) {
  return !NON_ISSUE_RESULTS.has(row?.result)
}

export function filterLogs(entries = [], session = '', filter = 'current') {
  return entries.filter(row => {
    if (filter === 'current') return row.session === session
    if (filter === 'issue') return isLogIssue(row)
    if (filter === 'login') return LOGIN_STEP_RE.test(row.step || '')
    if (filter === 'stats') return STATS_STEPS.has(row.step)
    return true
  })
}

export function formatLogTime(row) {
  const d = new Date(row?.at)
  if (Number.isNaN(d.getTime())) return '—'
  const pad = v => String(v).padStart(2, '0')
  return (
    pad(d.getMonth() + 1) +
    '/' +
    pad(d.getDate()) +
    ' ' +
    pad(d.getHours()) +
    ':' +
    pad(d.getMinutes()) +
    ':' +
    pad(d.getSeconds())
  )
}

export function formatLogCode(row) {
  return [row?.http ? 'HTTP ' + row.http : '', row?.code ? '业务码 ' + row.code : ''].filter(Boolean).join(' · ')
}

export function formatLogLine(row) {
  return [
    formatLogTime(row),
    LOG_NAMES[row?.step] || row?.step || '—',
    LOG_LABELS[row?.result] || row?.result || '—',
    formatLogCode(row),
    row?.ms ? row.ms + ' ms' : '',
  ]
    .filter(Boolean)
    .join('  ')
}
