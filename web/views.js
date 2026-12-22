// Pure view templates. Zero module state, zero inline style attributes (strict style-src 'self').
import { icon, rankEmblem } from './icons.js'
import {
  DETAIL_METRICS,
  LOG_GROUPS,
  LOG_LABELS,
  LOG_NAMES,
  MODES,
  ROLE_KEYS,
  ROLE_LABELS,
  SCALE_LABELS,
  THEME_LABELS,
  analyzeDetail,
  avatarUrl,
  clampPct,
  dash,
  esc,
  filterLogs,
  filterMatches,
  fmtDate,
  fmtDuration,
  fmtInt,
  fmtKda,
  fmtPct,
  fmtScore,
  formatLogCode,
  formatLogTime,
  isLogIssue,
  kdaRatio,
  parseNum,
  partyNames,
  primaryRoleKey,
  rankTier,
  sortParticipants,
  splitTag,
  summarizeMatches,
  winTone,
} from './format.js'

export function tagHtml(name) {
  const { base, tag } = splitTag(name)
  return tag ? esc(base) + '<span class="tag">' + esc(tag) + '</span>' : esc(base)
}

export function iconBtn(action, title, key, cls = '', attrs = '') {
  const classAttr = cls ? ' class="' + cls + '"' : ''
  const extra = attrs ? ' ' + attrs : ''
  return (
    '<button type="button" title="' +
    esc(title) +
    '" aria-label="' +
    esc(title) +
    '" data-act="' +
    action +
    '"' +
    classAttr +
    extra +
    '>' +
    icon(key) +
    '</button>'
  )
}

export function resultPill(result) {
  const cls = result === '胜' ? 'win' : result === '负' ? 'loss' : result === '平' ? 'draw' : ''
  return '<span class="result ' + cls + '">' + dash(result) + '</span>'
}

function noticeHtml(message, act = '', label = '') {
  return (
    '<div class="notice" role="alert">' +
    icon('alert', 16) +
    '<span class="grow selectable">' +
    esc(message) +
    '</span>' +
    (act ? '<button type="button" data-act="' + act + '">' + esc(label) + '</button>' : '') +
    '</div>'
  )
}

function libraryItems(items, currentId, options = {}) {
  const { history = false, softFav = false } = options
  return items
    .map(p => {
      const isCurrent = p.id === currentId
      const activeCls = isCurrent ? (softFav && p.favorite ? 'active-soft' : 'active') : ''
      const mark = history
        ? p.favorite
          ? '<span class="dot favDot" aria-hidden="true"></span>'
          : '<span class="dot" aria-hidden="true"></span>'
        : '<span class="starred">' + icon('star', 14) + '</span>'
      return (
        '<div class="asideItem ' +
        activeCls +
        '">' +
        '<button type="button" data-act="player" data-id="' +
        esc(p.id) +
        '" title="' +
        esc(p.note ? p.note + ' · ' + p.name : p.name) +
        '">' +
        mark +
        '<span class="grow"><span class="ellipsis block">' +
        esc(p.note || p.name) +
        '</span>' +
        (p.note ? '<p class="ellipsis">' + esc(p.name) + '</p>' : '') +
        '</span></button>' +
        (history ? iconBtn('forget', '从最近查询删除', 'close', 'del', 'data-id="' + esc(p.id) + '"') : '') +
        '</div>'
      )
    })
    .join('')
}

export function renderAccountButton(account) {
  const firstChar = account.signedIn ? esc(Array.from(account.name || '我')[0] || '我') : icon('user')
  return (
    '<span class="avatar ' +
    (account.signedIn ? 'online' : '') +
    '">' +
    firstChar +
    '</span>' +
    '<span class="grow"><b class="ellipsis">' +
    (account.signedIn ? esc(account.name || '我的战网') : '登录网易大神') +
    '</b><small>' +
    (account.signedIn ? '我的战绩' : '扫码或手动凭据') +
    '</small></span>' +
    icon('chevron', 14)
  )
}

export function renderLibraryView(lib, currentId, indexIssue = '') {
  const favorites = lib?.favorites || []
  const history = lib?.history || []
  return (
    (indexIssue
      ? '<p class="formError indexIssue">临时模式 · 收藏与历史仅本次有效<br>' + esc(indexIssue) + '</p>'
      : '') +
    '<div class="groupHead">' +
    icon('star', 15) +
    ' 收藏夹 <span class="count">' +
    favorites.length +
    '</span></div>' +
    (libraryItems(favorites, currentId) || '<p class="asideEmpty">点玩家名旁的星标<br>把常查的人放在这里</p>') +
    '<div class="groupHead">' +
    icon('history', 15) +
    ' 最近查询 <span class="count">' +
    (history.length || '') +
    '</span>' +
    (history.length ? iconBtn('clearHistory', '清空最近查询', 'clear') : '') +
    '</div>' +
    (libraryItems(history, currentId, { history: true, softFav: true }) || '<p class="asideEmpty">还没有查询记录</p>')
  )
}

export function renderQuickListView(lib, currentId) {
  const favorites = lib?.favorites || []
  const history = (lib?.history || []).filter(p => !p.favorite)
  if (!favorites.length && !history.length) {
    return '<p class="asideEmpty">还没有收藏或查询记录</p>'
  }
  return (
    (favorites.length
      ? '<div class="quickSection"><div class="quickLabel">收藏夹</div>' + libraryItems(favorites, currentId) + '</div>'
      : '') +
    (history.length
      ? '<div class="quickSection"><div class="quickLabel">最近查询</div>' +
        libraryItems(history, currentId, { history: true }) +
        '</div>'
      : '')
  )
}

export function renderWelcomeView(account) {
  const logged = account.signedIn
  return (
    '<div class="welcome">' +
    '<section class="scene"><div>' +
    '<div class="eyebrow">守望先锋 · 国服</div>' +
    '<h1>' +
    (logged ? '查找玩家战绩' : '登录网易大神') +
    '</h1>' +
    '<p>' +
    (logged
      ? '输入完整战网名，查看赛季段位、<br>常用英雄和近期对局。'
      : '使用已绑定战网的大神账号，<br>查看段位、近期对局和双方数据。') +
    '</p>' +
    '<div class="actions">' +
    (logged
      ? '<button type="button" class="primary" data-act="focus">' + icon('search') + ' 查询玩家</button>'
      : '<button type="button" class="primary" data-act="login">' +
        icon('scan') +
        ' 扫码登录</button><button type="button" class="alt" data-act="manual">' +
        icon('key') +
        ' 手动凭据</button>') +
    '</div></div></section>' +
    '<div class="guide">' +
    '<section class="guideItem"><span class="square">' +
    icon('search', 21) +
    '</span><div><h3>按战网名查人</h3><p>可以直接粘贴含编号的聊天文本，也支持全角 ＃。</p></div><span class="example">示例玩家#1234</span></section>' +
    '<section class="guideItem"><span class="square">' +
    icon('history', 21) +
    '</span><div><h3>找回同局玩家</h3><p>输入昵称、数字 ID 或备注，搜索本机见过的玩家。</p></div><span class="example">仅本机记录</span></section>' +
    '</div>' +
    '<div class="footnote">' +
    icon('lock', 14) +
    ' 战绩凭据由当前 Windows 用户加密保存</div></div>'
  )
}

function renderBreadcrumb(stack, currentName) {
  if (!stack.length) return ''
  const prevName = stack.at(-1).current.player.name
  if (stack.length === 1) {
    return (
      '<nav class="trail" aria-label="返回导航"><button type="button" class="back" data-act="back">' +
      icon('back', 16) +
      ' 返回 ' +
      esc(prevName) +
      '</button></nav>'
    )
  }
  const crumbs = stack
    .map(
      (item, idx) =>
        '<button type="button" class="crumb" data-act="jump" data-depth="' +
        idx +
        '" title="回到 ' +
        esc(item.current.player.name) +
        '">' +
        esc(splitTag(item.current.player.name).base) +
        '</button><span class="crumbSep" aria-hidden="true">›</span>'
    )
    .join('')
  return (
    '<nav class="trail" aria-label="返回导航">' +
    '<button type="button" class="back" data-act="back">' +
    icon('back', 16) +
    ' 返回 ' +
    esc(splitTag(prevName).base) +
    '</button>' +
    '<div class="crumbs">' +
    crumbs +
    '<span class="crumbNow ellipsis">' +
    esc(splitTag(currentName).base) +
    '</span></div></nav>'
  )
}

export function renderPlayerHeader(profile, favBusy = false) {
  const p = profile.player
  const hasLevel = profile.level !== '' && profile.level != null
  const hasHours = profile.hours !== '' && profile.hours != null
  const meta = [profile.title, hasLevel ? '等级 ' + profile.level : '', hasHours ? profile.hours + ' 小时' : '']
    .filter(Boolean)
    .map(esc)
    .join('　·　')
  const iconHref = avatarUrl(profile.icon)
  const avatarImg = iconHref ? '<img referrerpolicy="no-referrer" alt="" src="' + esc(iconHref) + '">' : ''
  const initial = esc(Array.from(p.name || '玩')[0] || '玩')
  return (
    '<span class="avatar">' +
    initial +
    avatarImg +
    '</span>' +
    '<div class="grow"><div class="row"><h1 class="ellipsis selectable" title="' +
    esc(p.name) +
    '">' +
    tagHtml(p.name) +
    '</h1>' +
    (p.note ? '<span class="note ellipsis" title="' + esc(p.note) + '">' + esc(p.note) + '</span>' : '') +
    '</div><p class="ellipsis">' +
    (meta || '国服 · 战网玩家') +
    '</p></div>' +
    '<nav>' +
    iconBtn(
      'favorite',
      p.favorite ? '取消收藏' : '收藏玩家',
      'star',
      p.favorite ? 'starred' : '',
      'aria-pressed="' + String(Boolean(p.favorite)) + '"' + (favBusy ? ' disabled' : '')
    ) +
    iconBtn('note', '编辑备注', 'edit') +
    iconBtn('copy', '复制战绩摘要', 'copy') +
    iconBtn('refresh', '刷新战绩', 'refresh') +
    '</nav>'
  )
}

export function renderRoleCards(profile, compact = false) {
  const roles = Array.isArray(profile?.roles) ? profile.roles : []
  const mainKey = compact ? '' : primaryRoleKey(roles)
  return (
    '<div class="roles">' +
    ROLE_KEYS.map(k => {
      const r = roles.find(v => v.key === k) || {}
      const tier = rankTier(r.current)
      const unranked = tier === 'unranked'
      const winNum = parseNum(r.win)
      const tone = winTone(r.win)
      const isMain = mainKey && mainKey === k
      if (compact) {
        return (
          '<div class="role" data-tier="' +
          tier +
          '"' +
          (unranked ? ' data-unranked="true"' : '') +
          '><div class="roleHead">' +
          icon(k, 13) +
          ' ' +
          ROLE_LABELS[k] +
          '</div><b>' +
          esc(r.current || '未定级') +
          '</b></div>'
        )
      }
      return (
        '<div class="role" data-tier="' +
        tier +
        '"' +
        (isMain ? ' data-main="true"' : '') +
        (unranked ? ' data-unranked="true"' : '') +
        '><div class="roleHead"><span class="roleIcon">' +
        icon(k, 15) +
        '</span> ' +
        ROLE_LABELS[k] +
        (parseNum(r.games) != null ? '<small>' + fmtInt(r.games) + ' 场</small>' : '') +
        '</div>' +
        '<div class="rankRow"><span class="emblem" data-tier="' +
        tier +
        '">' +
        rankEmblem(tier) +
        '</span><div><strong>' +
        esc(r.current || '未定级') +
        '</strong><small>最高 ' +
        dash(r.peak) +
        '</small></div></div>' +
        '<div class="roleBottom"><span>胜率 <b class="tone-' +
        (tone || 'mid') +
        '">' +
        fmtPct(r.win) +
        '</b></span><span>KDA <b>' +
        dash(r.kda) +
        '</b></span></div>' +
        (winNum != null
          ? '<div class="winMeterWrap" aria-hidden="true"><progress class="winBar" data-tone="' +
            (tone || 'mid') +
            '" value="' +
            Math.max(0, Math.min(100, Math.round(winNum))) +
            '" max="100"></progress><i class="midTick"></i></div>'
          : '') +
        '</div>'
      )
    }).join('') +
    '</div>'
  )
}

function renderHeroChips(heroes = []) {
  if (!heroes.length) return '<small>暂无英雄数据</small>'
  return heroes
    .map(h => {
      const winText = fmtPct(h.win)
      const tone = winTone(h.win)
      const hasWin = winText !== '—'
      return (
        '<span class="hero" title="' +
        esc((h.name || '未知') + (hasWin ? ' · 胜率 ' + winText : '')) +
        '"><strong>' +
        esc(h.name || '未知') +
        '</strong>' +
        (parseNum(h.games) != null ? '<small>' + fmtInt(h.games) + ' 场</small>' : '') +
        (hasWin ? '<small class="heroWin tone-' + (tone || 'mid') + '">' + winText + '</small>' : '') +
        '</span>'
      )
    })
    .join('')
}

export function renderMainView({ account, current, stack, profileError, favBusy }) {
  const banner = profileError || account.notice
  const bannerHtml = banner
    ? noticeHtml(banner, profileError ? 'retry' : 'login', profileError ? '重试' : '登录')
    : ''
  if (!current) return bannerHtml + renderWelcomeView(account)
  const overallText =
    current.games !== '' && current.games != null
      ? fmtInt(current.games) + ' 场　胜率 ' + fmtPct(current.win)
      : '职责预选'
  return (
    bannerHtml +
    '<div class="profile">' +
    renderBreadcrumb(stack, current.player.name) +
    '<div class="row player" id="playerHeader">' +
    renderPlayerHeader(current, favBusy) +
    '</div>' +
    (current.warning ? noticeHtml(current.warning) : '') +
    '<section class="summary">' +
    '<div class="row spread"><h2>本赛季竞技</h2><small>' +
    overallText +
    '</small></div>' +
    renderRoleCards(current, false) +
    '<div class="heroes"><small>常用英雄</small>' +
    renderHeroChips(current.heroes || []) +
    '</div></section>' +
    '<section class="matches" id="matches"></section></div>'
  )
}

export function renderMatchCells(m) {
  const dur = fmtDuration(m.duration)
  const ratio = kdaRatio(m.kill, m.assist, m.death)
  const date = fmtDate(m.begin)
  const duration = dur ? ' · ' + dur : ''
  const hits = m.pending && parseNum(m.finalHit) == null ? '…' : fmtInt(m.finalHit)
  const retry = m.readFailed ? ' title="暂时无法读取这场数据，可点玩家名旁的刷新按钮重试"' : ''
  const party = m.partyNames?.length
    ? '<span class="partyBadge" title="开黑队友 ' + esc(m.partyNames.join('、')) + '">开黑 +' + m.partyNames.length + '</span>'
    : ''
  return (
    '<span class="row">' + resultPill(m.result) +
    '<span class="grow"><span class="mapLine"><span class="map ellipsis" title="' + esc(m.map) + '">' +
    dash(m.map) + '</span>' + party + '</span>' +
    '<small title="' + date + duration + '">' + date + (duration ? '<span class="duration">' + duration + '</span>' : '') + '</small></span></span>' +
    '<span class="ellipsis" title="' + esc(m.hero) + '">' + dash(m.hero) + '<small>' + fmtScore(m) + '</small></span>' +
    '<span class="kdaCell"><span class="kdaMain">' + fmtKda(m) + '</span>' +
    (ratio != null ? '<small>KDA ' + ratio.toFixed(1) + '</small>' : '') + '</span>' +
    '<span class="num finalHit" aria-label="最后一击 ' + hits + '"' + retry + '>' + hits + '</span>' +
    '<span class="num">' + fmtInt(m.damage) + '</span>' +
    '<span class="num">' + fmtInt(m.heal) + '</span>' +
    '<span class="num resistNum">' + fmtInt(m.resist) + '</span>' +
    icon('chevron', 14)
  )
}

export function renderMatchesSection({ matches, mode, page, pageEnd, listBusy, listError, filter }) {
  const tabs = Object.entries(MODES)
    .map(
      ([k, label]) =>
        '<button type="button" data-act="mode" data-mode="' +
        k +
        '" aria-pressed="' +
        String(mode === k) +
        '" class="' +
        (mode === k ? 'active' : '') +
        '">' +
        label +
        '</button>'
    )
    .join('')

  const summary = summarizeMatches(matches)
  const filtered = filterMatches(matches, filter)
  const hasFilter = filter.result !== 'all' || Boolean(filter.hero)

  let trendHtml = ''
  if (matches.length) {
    const streak =
      summary.streakCount >= 2
        ? '<span class="trendChip ' +
          (summary.streakType === '胜' ? 'win' : 'loss') +
          '">' +
          summary.streakCount +
          '连' +
          summary.streakType +
          '</span>'
        : ''
    const resultTabs = [
      ['all', '全部'],
      ['胜', '胜'],
      ['负', '负'],
    ]
      .map(
        ([val, text]) =>
          '<button type="button" data-act="matchResult" data-val="' +
          val +
          '" aria-pressed="' +
          String(filter.result === val) +
          '" class="' +
          (filter.result === val ? 'active' : '') +
          '">' +
          text +
          '</button>'
      )
      .join('')
    const heroSelect =
      summary.heroes.length > 1
        ? '<select id="heroFilter" aria-label="按本页英雄筛选"><option value="">全部英雄</option>' +
          summary.heroes
            .map(
              h =>
                '<option value="' +
                esc(h.name) +
                '"' +
                (filter.hero === h.name ? ' selected' : '') +
                '>' +
                esc(h.name) +
                ' (' +
                h.count +
                ')</option>'
            )
            .join('') +
          '</select>'
        : ''
    trendHtml =
      '<div class="trendBar">' +
      '<div class="trendStats">' +
      '<span>本页 <b>' +
      summary.total +
      '</b> 场</span>' +
      '<span class="sep">·</span>' +
      '<span><b class="tone-high">' +
      summary.wins +
      '胜</b> <b class="tone-low">' +
      summary.losses +
      '负</b>' +
      (summary.draws ? ' ' + summary.draws + '平' : '') +
      '</span>' +
      (summary.winRate != null ? '<span class="sep">·</span><span>胜率 <b>' + summary.winRate + '%</b></span>' : '') +
      (summary.avgKda ? '<span class="sep">·</span><span>综合 KDA <b>' + summary.avgKda + '</b></span>' : '') +
      streak +
      '</div>' +
      (matches.length > 1
        ? '<div class="trendFilters"><div class="filterPills" role="group" aria-label="按胜负筛选">' +
          resultTabs +
          '</div>' +
          heroSelect +
          '</div>'
        : '') +
      '</div>'
  }

  const rowsHtml = filtered
    .map(({ item, index }) =>
      '<button type="button" class="matchRow" data-act="detail" data-index="' + index + '" ' +
      (item.id && !listBusy ? '' : 'disabled') + '>' + renderMatchCells(item) + '</button>'
    )
    .join('')

  let bodyHtml
  if (rowsHtml) {
    bodyHtml =
      '<div class="matchRow heading"><span>结果 / 地图</span><span>英雄 / 比分</span><span>击杀 / 助攻 / 死亡</span><span class="num">最后一击</span><span class="num">伤害</span><span class="num">治疗</span><span class="num resistNum">抵挡</span><span></span></div>' +
      rowsHtml
  } else if (matches.length && hasFilter) {
    bodyHtml =
      '<div class="noData"><span>当前筛选条件下没有对局</span><button type="button" class="secondary" data-act="clearMatchFilter">清除筛选</button></div>'
  } else {
    bodyHtml =
      '<div class="noData">' +
      (listBusy ? '正在读取对局…' : listError ? '暂时无法显示对局' : '暂无' + MODES[mode] + '对局') +
      '</div>'
  }

  return (
    '<div class="matchHead"><h2>近期对局</h2><div class="row">' +
    (listBusy ? '<small>正在更新…</small>' : '') +
    '<div class="switch" role="group" aria-label="对局模式">' +
    tabs +
    '</div></div></div>' +
    (listError ? noticeHtml(listError, 'retryList', '重试') : '') +
    trendHtml +
    bodyHtml +
    (matches.length || page > 1
      ? '<div class="paging"><button type="button" data-act="prev" ' +
        (listBusy || page <= 1 ? 'disabled' : '') +
        '>上一页</button><small>第 ' +
        page +
        ' 页</small><button type="button" data-act="next" ' +
        (listBusy || pageEnd ? 'disabled' : '') +
        '>下一页</button></div>'
      : '')
  )
}

export function renderMiniBody({ account, current, mode, listBusy, favBusy }) {
  if (!current) {
    return (
      '<div class="miniLogin"><span class="mark"></span><b>' +
      (account.signedIn ? '输入战网名查询战绩' : '登录网易大神') +
      '</b><button type="button" class="primary" data-act="' +
      (account.signedIn ? 'focus' : 'login') +
      '">' +
      (account.signedIn ? '查询玩家' : '扫码登录') +
      '</button></div>'
    )
  }
  const p = current.player
  const last = (current.recent || []).slice(0, 5)
  const summary = summarizeMatches(last)
  const wr = summary.winRate != null ? summary.winRate + '%' : '—'
  const ratio = summary.avgKda || '—'
  const activeMode = current.recentMode || mode
  const nextMode = activeMode === 'sport' ? 'leisure' : 'sport'
  return (
    '<div class="row miniTop"><h3 class="ellipsis">' +
    tagHtml(p.name) +
    '</h3><small class="ellipsis grow">' +
    esc(p.note) +
    '</small><button type="button" class="miniMode" data-act="mode" data-mode="' +
    nextMode +
    '" title="点击切换到' +
    MODES[nextMode] +
    '">' +
    MODES[activeMode] +
    '</button>' +
    iconBtn(
      'favorite',
      p.favorite ? '取消收藏' : '收藏玩家',
      'star',
      p.favorite ? 'starred' : '',
      'aria-pressed="' + String(Boolean(p.favorite)) + '"' + (favBusy ? ' disabled' : '')
    ) +
    iconBtn('refresh', '刷新', 'refresh') +
    '</div>' +
    renderRoleCards(current, true) +
    '<div class="row spread"><div class="miniResults">' +
    (last.map(m => resultPill(m.result)).join('') || '<small>' + (listBusy ? '更新中…' : '暂无对局') + '</small>') +
    '</div><small>胜率 ' +
    wr +
    '　KDA ' +
    ratio +
    '</small></div>'
  )
}

export function miniHintText({ current, mode, profileError, listError, listBusy }) {
  if (!current) return '置顶小窗'
  if (profileError) return profileError
  if (listError) return listError
  const last = (current.recent || []).slice(0, 5)
  const activeMode = MODES[current.recentMode || mode]
  if (!last.length) return listBusy ? '正在更新' + activeMode + '…' : '暂无' + activeMode + '对局'
  return '近 ' + last.length + ' 场' + activeMode
}

const SORTABLE_COLUMNS = [{ key: 'kda', label: '击 / 助 / 死' }, ...DETAIL_METRICS]

function renderTeamCompare(totals, teamTitle) {
  const rows = [
    ['击杀', totals.team.kill, totals.enemy.kill],
    ['最后一击', totals.team.finalHit, totals.enemy.finalHit],
    ['伤害', totals.team.damage, totals.enemy.damage],
    ['治疗', totals.team.heal, totals.enemy.heal],
  ].filter(([, a, b]) => a != null || b != null)
  if (!rows.length) return ''
  return (
    '<div class="teamCompare" aria-label="双方团队总数据对比">' +
    rows
      .map(([label, a, b]) => {
        const pct = a != null && b != null && a + b > 0 ? Math.round((a / (a + b)) * 100) : null
        return (
          '<div class="cmpItem">' +
          '<div class="cmpNums"><b class="teamVal">' +
          fmtInt(a) +
          '</b><span>' +
          label +
          '</span><b class="enemyVal">' +
          fmtInt(b) +
          '</b></div>' +
          (pct == null ? '' : `<progress class="vsBar" value="${pct}" max="100" aria-label="${teamTitle}${label}占比 ${pct}%"></progress>`) +
          '</div>'
        )
      })
      .join('') +
    '</div>'
  )
}

export function renderScoreDialog({ info, subjectId, sortState, chainBusyId = '', detailError = '' }) {
  const duration = fmtDuration(info.duration)
  const { totals, peaks, uniquePeaks } = analyzeDetail(info)
  const roster = [...(info.team || []), ...(info.enemy || [])]
  const me = roster.find(v => v.isMe)
  const subject = roster.find(v => v.id && v.id === subjectId)
  const anchor = me || subject
  const hasParties = roster.some(v => v.partyGroup > 0)
  const partyHint = (hasParties ? '同色同组，悬停查看组排队友。' : '') +
    (roster.some(v => v.partyPartial) ? ' * 表示关联不完整。' : '')
  const teamTitle = info.team?.includes(me) ? '我方' : '查看方'
  const enemyTitle = info.enemy?.includes(me) ? '我方' : '对方'

  const sortHead = col => {
    const active = sortState.key === col.key
    const ariaSort = active ? (sortState.dir === 'asc' ? 'ascending' : 'descending') : 'none'
    const marker = active ? (sortState.dir === 'asc' ? ' ↑' : ' ↓') : ''
    return (
      '<th aria-sort="' +
      ariaSort +
      '"><button type="button" class="sortBtn' +
      (active ? ' sorted' : '') +
      '" data-act="sortScore" data-sort="' +
      col.key +
      '">' +
      col.label +
      marker +
      '</button></th>'
    )
  }

  const metricCell = (val, key) => {
    const n = parseNum(val)
    const max = peaks[key]
    const topTarget = uniquePeaks[key]
    const isTop = n != null && topTarget > 0 && n === topTarget
    const pct = clampPct(val, max)
    return (
      '<td class="metricTd' +
      (isTop ? ' isTop' : '') +
      '"><span class="metricVal">' +
      (isTop ? '<i class="topMark" title="全场最高" aria-label="全场最高">★</i>' : '') +
      fmtInt(val) +
      '</span>' +
      (pct > 0 ? '<progress class="metricBar" value="' + pct + '" max="100" aria-hidden="true"></progress>' : '') +
      '</td>'
    )
  }

  const renderTeam = (title, rawTeam, bans, sideKey) => {
    const team = sortParticipants(rawTeam || [], sortState.key, sortState.dir)
    const sum = totals[sideKey]
    const banChips = (bans || []).length
      ? '<div class="banList"><small>禁用</small>' +
        bans.map(b => '<span class="banChip">' + esc(b) + '</span>').join('') +
        '</div>'
      : ''
    return (
      '<section class="scoreTeam"><div class="teamHeading">' +
      '<strong>' +
      title +
      ' · ' +
      team.length +
      ' 人</strong>' +
      '<small class="teamSummary">' +
      fmtInt(sum.kill) +
      ' 击杀 · ' +
      fmtInt(sum.damage) +
      ' 伤害 · ' +
      fmtInt(sum.heal) +
      ' 治疗</small>' +
      banChips +
      '</div><div class="tableWrap"><table><thead><tr><th>' + (hasParties ? '玩家 / 组排' : '玩家') + '</th><th>英雄</th><th class="colRank">段位</th>' +
      SORTABLE_COLUMNS.map(sortHead).join('') +
      '</tr></thead><tbody>' +
      team
        .map(v => {
          const group = Number.isSafeInteger(v.partyGroup) && v.partyGroup > 0 ? v.partyGroup : 0
          const rowClass = v === me ? 'self' : v === subject ? 'subject' : group ? 'party' : ''
          const partyLabel = (group <= 26 ? String.fromCharCode(64 + group) : String(group)) + '组' + (v.partyPartial ? '*' : '')
          const direct = rawTeam.includes(anchor) && anchor?.partyWith?.includes(v.id)
          const badge = v === me ? '我' : v === subject ? '查看中' : ''
          const canJump = Boolean(v.id && v.name && v !== subject)
          const jumping = canJump && chainBusyId === v.id
          const tier = rankTier(v.rank)
          const ratio = kdaRatio(v.kill, v.assist, v.death)
          const names = partyNames(v, rawTeam)
          const groupTitle = partyLabel + (direct ? (me ? ' · 与我开黑' : ' · 与当前查看的玩家开黑') : '') +
            (v.partyPartial ? ' · 关联不完整' : '') + (names.length ? '\n组排队友 ' + names.join('、') : '')
          const title = esc((v.name || '') + (names.length ? '\n开黑队友 ' + names.join('、') : ''))
          const playerCell = canJump
            ? '<button type="button" class="playerLink" data-act="chain" title="' +
              title +
              '" data-id="' +
              esc(v.id) +
              '"' +
              (chainBusyId ? ' disabled' : '') +
              '>' +
              (jumping ? '正在加载…' : tagHtml(v.name)) +
              '</button>'
            : '<span class="playerPlain selectable" title="' + title + '">' + (v.name ? tagHtml(v.name) : '—') + '</span>'
          return (
            '<tr' + (group ? ' data-party="' + group + '" data-tone="' + ((group - 1) % 8 + 1) + '"' : '') + ' class="' +
            rowClass +
            '"><td class="playerCell"><div class="identity">' +
            playerCell +
            (badge ? '<span class="playerBadge">' + badge + '</span>' : '') +
            (group ? '<span class="partyBadge" title="' + esc(groupTitle) + '">' + partyLabel + '</span>' : '') +
            '</div></td><td title="' + esc(v.hero) + '">' +
            dash(v.hero) +
            '</td><td class="colRank" title="' + esc(v.rank) + '"><span class="rankDot" data-tier="' +
            tier +
            '" aria-hidden="true"></span>' +
            dash(v.rank) +
            '</td><td title="' +
            (ratio != null ? 'KDA ' + ratio.toFixed(2) : '') +
            '">' +
            fmtKda(v) +
            '</td>' +
            DETAIL_METRICS.map(({ key }) => metricCell(v[key], key)).join('') +
            '</tr>'
          )
        })
        .join('') +
      '</tbody></table></div></section>'
    )
  }

  return (
    '<div class="dlgHead">' +
    resultPill(info.result) +
    '<h2 id="scoreTitle" tabindex="-1">' +
    esc(info.map || '单局明细') +
    '　' +
    fmtScore(info) +
    '</h2><small>' +
    duration +
    '</small>' +
    iconBtn('scoreClose', '关闭明细', 'close') +
    '</div><div class="dialogBody">' +
    renderTeamCompare(totals, teamTitle) +
    renderTeam(teamTitle, info.team, info.bans, 'team') +
    renderTeam(enemyTitle, info.enemy, info.enemyBans, 'enemy') +
    (detailError
      ? noticeHtml(detailError)
      : '<p class="small">点击数值列头排序，点击蓝色昵称查看战绩。' + partyHint + '</p>') +
    '</div>'
  )
}

export function renderManualLoginBody() {
  return (
    '<div class="switch" role="group" aria-label="登录方式"><button type="button" data-act="loginPanel" aria-pressed="false">官网扫码</button><button type="button" data-act="manual" aria-pressed="true" class="active">手动凭据</button></div>' +
    '<form id="authForm" autocomplete="off">' +
    '<label>角色 ID<input id="role" maxlength="20" inputmode="numeric" placeholder="role_id · 粘贴 JSON 时可留空" autocomplete="off"></label>' +
    '<label>战绩 Token 或凭据 JSON<input id="token" required maxlength="16384" type="password" placeholder="粘贴已有凭据" autocomplete="new-password" spellcheck="false"></label>' +
    '<p class="help">支持 role_id 或 roleId 与 token 两个字段，也可粘贴含 result 的 JSON。请勿填写账号密码或整段 Cookie。</p>' +
    '<button type="submit" class="primary">验证并登录</button></form>' +
    '<div class="helpBox">' +
    icon('shield', 17) +
    '<span>仅保存一个账号的战绩授权，由当前 Windows 用户加密。验证成功后才会替换已有凭据。</span></div>'
  )
}

export function renderSettingsBody(account, prefs, hotkeyIssue = '') {
  const keyField = (id, title, value, hint) =>
    '<label>' +
    title +
    '<input id="' +
    id +
    '" value="' +
    esc(value) +
    '" maxlength="28" placeholder="' +
    hint +
    '" autocomplete="off" spellcheck="false"></label>'
  return (
    '<div class="row"><span class="avatar ' +
    (account.signedIn ? 'online' : '') +
    '">' +
    icon('user') +
    '</span><div class="grow"><b class="ellipsis block">' +
    esc(account.name || (account.signedIn ? '已保存账号' : '未登录')) +
    '</b><small>网易大神 · 国服</small></div>' +
    (account.signedIn
      ? '<button type="button" class="text link" data-act="check">验证登录</button><button type="button" class="text" data-act="logout">退出登录</button>'
      : '<button type="button" class="secondary" data-act="loginPanel">登录</button>') +
    '</div>' +
    '<form id="settingsForm">' +
    '<div class="pair">' +
    '<label>外观<select id="selTheme">' +
    Object.entries(THEME_LABELS)
      .map(
        ([k, label]) =>
          '<option value="' + k + '"' + (prefs.theme === k ? ' selected' : '') + '>' + label + '</option>'
      )
      .join('') +
    '</select></label>' +
    '<label>界面缩放<select id="selScale">' +
    Object.entries(SCALE_LABELS)
      .map(
        ([k, label]) =>
          '<option value="' + k + '"' + ((prefs.scale || 'auto') === k ? ' selected' : '') + '>' + label + '</option>'
      )
      .join('') +
    '</select></label>' +
    '</div>' +
    '<p class="small">界面缩放可按 1080p、2K/4K 或混合 DPI 屏幕调节密度，自动适配会随窗口尺寸平滑调整。</p>' +
    '<div class="pair">' +
    keyField('keyMain', '主窗显隐', prefs.mainKey, 'Ctrl+Shift+O') +
    keyField('keyMini', '小窗切换', prefs.miniKey, 'Ctrl+Shift+M') +
    '</div>' +
    (hotkeyIssue ? '<p class="formError">' + esc(hotkeyIssue) + '</p>' : '') +
    '<p class="small">全局热键默认关闭。输入组合键后保存启用，留空即关闭。</p>' +
    '<label class="row"><input id="exitOnClose" type="checkbox"' +
    (prefs.exitOnClose ? ' checked' : '') +
    '>点 × 直接退出，取消勾选则收到托盘</label>' +
    '<button class="primary" type="submit">保存设置</button></form>' +
    '<button type="button" class="secondary" data-act="logs">' +
    icon('list') +
    ' 诊断日志 ' +
    icon('chevron', 14) +
    '</button>' +
    '<div class="row spread">' +
    (account.signedIn ? '<button type="button" class="text" data-act="loginPanel">更换账号</button>' : '') +
    '<button type="button" class="text" data-act="purge">清空本地玩家记录</button>' +
    '<button type="button" class="text" data-act="exit">退出程序</button></div>'
  )
}

export function renderLogsShell() {
  return (
    '<div class="row spread"><div class="switch" id="logFilter" role="group" aria-label="日志筛选"></div>' +
    iconBtn('reloadLogs', '刷新日志', 'refresh') +
    '</div>' +
    '<div class="row spread"><small id="logInfo"></small><small>最新在前 · 最多 200 条</small></div>' +
    '<div class="logTable"><div class="logHead"><span>时间</span><span>事件</span><span>结果</span><span>状态码</span><span class="num">耗时</span></div><div id="logRows"></div></div>' +
    '<div class="small">仅记录事件、结果、状态码和耗时。二维码、凭据、玩家名和请求原文不会写入日志。</div>' +
    '<div id="logExport" hidden></div>' +
    '<div class="row"><button type="button" data-act="settings">' +
    icon('back', 15) +
    '设置</button><button type="button" class="text" data-act="clearLogs">清空日志</button><div class="grow"></div>' +
    '<button type="button" class="secondary" data-act="copyLogs">复制摘要</button>' +
    '<button type="button" class="primary" data-act="exportLogs">导出 JSON</button></div>'
  )
}

export function renderLogsContent(journal, logFilter) {
  const rows = filterLogs(journal.entries || [], journal.session, logFilter)
  const filterHtml = Object.entries(LOG_GROUPS)
    .map(
      ([k, label]) =>
        '<button type="button" data-act="filterLog" data-filter="' +
        k +
        '" aria-pressed="' +
        String(logFilter === k) +
        '" class="' +
        (logFilter === k ? 'active' : '') +
        '">' +
        label +
        '</button>'
    )
    .join('')
  const infoText =
    (journal.volatile ? '日志目录暂不可写，当前记录仅在内存中　' : '') +
    rows.length +
    ' 条 · ' +
    rows.filter(isLogIssue).length +
    ' 条异常'
  const rowsHtml =
    rows
      .map(row => {
        const cls = isLogIssue(row) ? 'loss' : row.result === 'ok' ? 'win' : 'neutral'
        return (
          '<div class="logRow">' +
          '<time>' +
          formatLogTime(row) +
          '</time>' +
          '<span class="ellipsis">' +
          esc(LOG_NAMES[row.step] || row.step) +
          '</span>' +
          '<span class="state ' +
          cls +
          '">' +
          esc(LOG_LABELS[row.result] || row.result) +
          '</span>' +
          '<span class="logCode">' +
          esc(formatLogCode(row) || '—') +
          '</span>' +
          '<small>' +
          (row.ms ? row.ms + ' ms' : '—') +
          '</small></div>'
        )
      })
      .join('') || '<div class="noData">暂无符合条件的记录</div>'
  return { filterHtml, infoText, rowsHtml }
}

export function renderCandidates(rows) {
  if (!rows.length) return '<p>本机未找到该玩家，请输入完整的 昵称#编号。</p>'
  return rows
    .map(
      (p, i) =>
        '<button type="button" role="option" id="cand-' +
        i +
        '" aria-selected="false" data-act="candidate" data-index="' +
        i +
        '"><span class="ellipsis">' +
        tagHtml(p.name) +
        '</span>' +
        (p.note ? '<span class="note ellipsis">' + esc(p.note) + '</span>' : '') +
        '<small>' +
        (p.favorite ? '收藏' : p.last ? '历史' : p.id ? '同局' : '查战网名') +
        '</small></button>'
    )
    .join('')
}

export function renderConfirmBody(text, act, caption) {
  return (
    '<p class="help">' +
    esc(text) +
    '</p><div class="actionsRight"><button type="button" data-act="panelClose">取消</button><button type="button" class="danger" data-act="' +
    act +
    '">' +
    esc(caption) +
    '</button></div>'
  )
}

export function renderNoteBody(player) {
  return (
    '<form id="noteForm"><label>' +
    esc(player.name) +
    '<input id="note" maxlength="64" placeholder="例如 常用重装" value="' +
    esc(player.note) +
    '"></label><button type="submit" class="primary">保存备注</button></form>'
  )
}
