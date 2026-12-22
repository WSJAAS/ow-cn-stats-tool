// Unit tests for pure frontend formatting, stat aggregation, sorting, filtering and safe view rendering.
import test from 'node:test'
import assert from 'node:assert/strict'
import {
  LOG_LABELS,
  LOG_NAMES,
  SCALE_LABELS,
  analyzeDetail,
  avatarUrl,
  copySummaryText,
  esc,
  filterLogs,
  filterMatches,
  fmtDate,
  fmtDuration,
  fmtInt,
  fmtPct,
  isSamePlayer,
  kdaRatio,
  rankTier,
  sortParticipants,
  summarizeMatches,
} from '../web/format.js'
import { icon, rankEmblem } from '../web/icons.js'
import {
  renderLibraryView,
  renderLogsContent,
  renderLogsShell,
  renderMainView,
  renderMatchesSection,
  renderMiniBody,
  renderQuickListView,
  renderScoreDialog,
  renderSettingsBody,
} from '../web/views.js'

test('格式化保留零值、容错百分号并对时长小数秒取整', () => {
  assert.equal(fmtInt(0), '0')
  assert.equal(fmtInt(''), '—')
  assert.equal(fmtInt(10452), '10,452')
  assert.equal(fmtPct(0), '0%')
  assert.equal(fmtPct('55.56'), '55.6%')
  assert.equal(fmtPct('57.6%'), '57.6%')
  assert.equal(fmtPct(''), '—')
  assert.equal(fmtDuration(804), '13′24″')
  assert.equal(fmtDuration('804.6'), '13′25″')
  assert.equal(fmtDuration(0), '0′00″')
  assert.match(fmtDate(1797603300000), /^\d{2}\/\d{2} \d{2}:\d{2}$/)
  assert.equal(fmtDate('invalid-date'), '—')
  assert.equal(rankTier('钻石 2'), 'diamond')
  assert.equal(rankTier('未定级'), 'unranked')
})

test('头像白名单与同一玩家原地刷新判定', () => {
  assert.equal(avatarUrl('https://img.166.net/a.png'), 'https://img.166.net/a.png')
  assert.equal(avatarUrl('https://evil.example/a.png'), '')
  assert.equal(avatarUrl('javascript:alert(1)'), '')
  assert.equal(isSamePlayer({ player: { id: '1' } }, { player: { id: '1' } }), true)
  assert.equal(isSamePlayer({ player: { id: '1' } }, { player: { id: '2' } }), false)
  assert.equal(isSamePlayer(null, { player: { id: '2' } }), false)
})

test('近期对局走势汇总与本地筛选保持原始索引不错位', () => {
  const rows = [
    { id: 'm1', result: '胜', hero: '天使', kill: '10', assist: '20', death: '2' },
    { id: 'm2', result: '胜', hero: '猎空', kill: '20', assist: '5', death: '5' },
    { id: 'm3', result: '负', hero: '天使', kill: '5', assist: '10', death: '5' },
  ]
  const sum = summarizeMatches(rows)
  assert.equal(sum.total, 3)
  assert.equal(sum.wins, 2)
  assert.equal(sum.losses, 1)
  assert.equal(sum.winRate, 67)
  assert.equal(sum.streakType, '胜')
  assert.equal(sum.streakCount, 2)
  assert.equal(sum.avgKda, ((10 + 20 + 20 + 5 + 5 + 10) / 12).toFixed(2))
  assert.deepEqual(sum.heroes, [
    { name: '天使', count: 2 },
    { name: '猎空', count: 1 },
  ])

  const onlyLoss = filterMatches(rows, { result: '负', hero: '' })
  assert.equal(onlyLoss.length, 1)
  assert.equal(onlyLoss[0].index, 2)
  assert.equal(onlyLoss[0].item.id, 'm3')

  const onlyTracer = filterMatches(rows, { result: 'all', hero: '猎空' })
  assert.equal(onlyTracer.length, 1)
  assert.equal(onlyTracer[0].index, 1)
})

test('单局明细团队汇总、全场峰值与多列排序', () => {
  const detail = {
    map: '国王大道',
    result: '胜',
    home: '3',
    away: '2',
    duration: '804',
    bans: ['猎空'],
    enemyBans: [],
    team: [
      { id: '1', name: '甲#1111', hero: '天使', rank: '钻石 2', kill: '5', assist: '25', death: '2', damage: '1000', heal: '12000', resist: '0', taken: '2000', received: '1500' },
      { id: '2', name: '乙#2222', hero: '猎空', rank: '大师 4', kill: '28', assist: '6', death: '4', damage: '14500', heal: '0', resist: '0', taken: '4000', received: '3000' },
    ],
    enemy: [
      { id: '3', name: '丙#3333', hero: '莱因哈特', rank: '钻石 3', kill: '12', assist: '8', death: '7', damage: '9000', heal: '0', resist: '18000', taken: '11000', received: '9500' },
    ],
  }
  const { totals, peaks, uniquePeaks } = analyzeDetail(detail)
  assert.equal(totals.team.kill, 33)
  assert.equal(totals.team.damage, 15500)
  assert.equal(totals.enemy.resist, 18000)
  assert.equal(peaks.damage, 14500)
  assert.equal(peaks.heal, 12000)
  assert.equal(peaks.resist, 18000)
  assert.equal(uniquePeaks.damage, 14500)
  // 全员相等时不应标出唯一最高
  const tieDetail = { team: [{ damage: '100' }, { damage: '100' }, { damage: '100' }], enemy: [] }
  assert.equal(analyzeDetail(tieDetail).uniquePeaks.damage, 0)
  const twoLeaders = { team: [{ damage: 8 }, { damage: 8 }], enemy: [{ damage: 2 }] }
  assert.equal(analyzeDetail(twoLeaders).uniquePeaks.damage, 0)
  assert.doesNotMatch(renderScoreDialog({ info: twoLeaders, subjectId: 'self', sortState: { key: '' } }), /全场最高/)

  assert.equal(kdaRatio('5', '25', '2'), 15)
  const byDmg = sortParticipants(detail.team, 'damage', 'desc')
  assert.equal(byDmg[0].id, '2')
  const byKdaAsc = sortParticipants(detail.team, 'kda', 'asc')
  assert.equal(byKdaAsc[0].id, '2')
})

test('本人、查看中的玩家、直接开黑队友按身份标记，排序不改变关系', () => {
  const team = [
    { id: '1', name: '同名#1111', isMe: true, partyWith: ['2'], partyGroup: 1, partyPartial: true, finalHit: '0' },
    { id: '2', name: '海风#2222', partyWith: ['1', '3'], partyGroup: 1, partyPartial: true, finalHit: '12' },
    { id: '3', name: '同名#3333', partyWith: ['2'], partyGroup: 1, partyPartial: true, finalHit: '3' },
  ]
  const enemy = [{ id: '4', name: '海风#4444', finalHit: '9' }]
  const sortState = { key: 'finalHit', dir: 'desc' }
  const info = { team, enemy }
  const { totals, uniquePeaks } = analyzeDetail(info)
  assert.equal(totals.team.finalHit, 15)
  assert.equal(totals.enemy.finalHit, 9)
  assert.equal(uniquePeaks.finalHit, 12)
  assert.deepEqual(sortParticipants(team, 'finalHit', 'desc').map(p => p.id), ['2', '3', '1'])
  const peer = renderScoreDialog({ info, subjectId: '2', sortState })
  assert.equal(peer.match(/data-sort="finalHit">最后一击 ↓/g)?.length, 2)
  assert.equal(peer.match(/>我<\//g)?.length, 1)
  assert.equal(peer.match(/>A组\*<\//g)?.length, 3)
  assert.equal(peer.match(/与我开黑/g)?.length, 1)
  assert.match(peer, /与我开黑/)
  assert.match(peer, /title="海风#2222\n开黑队友 同名#1111、同名#3333"/)
  assert.match(peer, /title="同名#1111\n开黑队友 海风#2222"/)
  assert.match(peer, />查看中</)
  assert.match(peer, /data-act="chain"[^>]*data-id="1"/)
  assert.doesNotMatch(peer, /data-act="chain"[^>]*data-id="2"/)
  const own = renderScoreDialog({ info, subjectId: '1', sortState })
  assert.match(own, />我</)
  assert.doesNotMatch(own, />查看中</)
  const other = renderScoreDialog({ info: { team: team.slice(1), enemy }, subjectId: '2', sortState })
  assert.doesNotMatch(other, />我<|与我开黑|单排/)
  assert.match(other, /与当前查看的玩家开黑/)
  assert.equal(other.match(/>A组\*<\//g)?.length, 2)
  const opposite = renderScoreDialog({ info: { team: enemy, enemy: team }, subjectId: '4', sortState })
  assert.equal(opposite.match(/>A组\*<\//g)?.length, 3)
  assert.match(opposite, /<strong>查看方 · 1 人<\/strong>/)
  assert.match(opposite, /<strong>我方 · 3 人<\/strong>/)
  const absent = renderScoreDialog({ info: { team: [{}, {}], enemy: [] }, subjectId: '', sortState })
  assert.doesNotMatch(absent, />我<|>查看中<|data-party=|单排/)
})

test('组号按整场分配，排序后仍跟随玩家，组排标记不覆盖本人身份', () => {
  const info = {
    team: [1, 2, 1, 2, 0].map((partyGroup, i) => ({ id: 'a' + i, name: '队友' + i, partyGroup, isMe: i === 0, kill: i })),
    enemy: [3, 4, 4, 3, 0].map((partyGroup, i) => ({ id: 'b' + i, name: '对手' + i, partyGroup, kill: i })),
  }
  for (const dir of ['asc', 'desc']) {
    const html = renderScoreDialog({ info, subjectId: 'b2', sortState: { key: 'kill', dir } })
    assert.equal(html.match(/data-party=/g)?.length, 8)
    for (const [name, group, letter] of [['队友0', 1, 'A'], ['队友3', 2, 'B'], ['对手0', 3, 'C'], ['对手2', 4, 'D']]) {
      const row = html.split('</tr>').find(r => r.includes(name))
      assert.ok(row.includes('data-party="' + group + '" data-tone="' + group + '"'))
      assert.ok(row.includes('>' + letter + '组</span>'))
    }
    assert.match(html, />我<\/span>/)
    assert.match(html, />查看中<\/span>/)
  }
})

test('记分板不把缺失值当零，也不把局部小计当团队总计', () => {
  const info = {
    team: [{ kill: '0', damage: '', heal: '30', finalHit: '' }, { kill: '0', damage: null, heal: '', finalHit: 0 }],
    enemy: [{ kill: '5', damage: '150', heal: '10' }],
  }
  const { totals } = analyzeDetail(info)
  assert.equal(totals.team.damage, null)
  assert.equal(totals.team.heal, null)
  assert.equal(totals.team.kill, 0)
  assert.equal(totals.team.finalHit, null)
  assert.equal(analyzeDetail(info).uniquePeaks.finalHit, 0)
  assert.equal(sortParticipants(info.team, 'finalHit', 'asc')[0].finalHit, 0)
  assert.equal(analyzeDetail({ team: [] }).totals.team.damage, null)
  const html = renderScoreDialog({ info, subjectId: 'self', sortState: { key: '' } })
  assert.match(html, /0 击杀 · — 伤害 · — 治疗/)
  assert.doesNotMatch(html, /查看方(伤害|治疗|最后一击)占比/)
  assert.match(html, /查看方击杀占比 0%/)
  assert.doesNotMatch(html, /全场最高/)
})

test('未知赛果不能拼出连胜，也不能进入胜率分母', () => {
  const sum = summarizeMatches([{ result: '胜' }, { result: '' }, { result: '胜' }, { result: '未知' }])
  assert.equal(sum.streakCount, 1)
  assert.equal(sum.winRate, 100)
  assert.equal(sum.played, 2)
  assert.equal(fmtDuration('0'), '0′00″')
  assert.equal(fmtDuration(null), '')
})

test('诊断日志补齐枚举映射并正确筛选', () => {
  assert.equal(LOG_LABELS.activity, '游戏活跃不足')
  assert.equal(LOG_NAMES.diagnostics, '诊断记录')
  assert.equal(LOG_NAMES['app-hidden'], '隐藏到托盘')
  const entries = [
    { session: 's1', step: 'validate', result: 'ok', at: '2026-12-19T01:00:00Z' },
    { session: 's1', step: 'matches', result: 'offline', at: '2026-12-19T01:01:00Z' },
    { session: 's2', step: 'check', result: 'expired', at: '2026-12-19T00:50:00Z' },
  ]
  assert.equal(filterLogs(entries, 's1', 'current').length, 2)
  assert.equal(filterLogs(entries, 's1', 'issue').length, 2)
  assert.equal(filterLogs(entries, 's1', 'login').length, 2)
  assert.equal(filterLogs(entries, 's1', 'stats').length, 1)
})

test('视图层零内联样式、转义恶意文本且增强数据完整呈现', () => {
  const xss = '<img src=x onerror=alert(1)>#9999'
  const profile = {
    player: { id: '1', name: xss, note: '<b>备注</b>', favorite: true },
    icon: '',
    title: '时空旅人',
    level: '0',
    hours: '12.5',
    games: '10',
    win: '60',
    roles: [{ key: 'tank', current: '钻石 2', peak: '大师 5', games: '10', win: '60', kda: '4.1' }],
    heroes: [{ name: '天使', games: '8', win: '62.5' }],
    recent: [],
  }
  const matches = [
    { id: 'm1', map: '国王大道', result: '胜', hero: '天使', home: '3', away: '2', begin: 1797603300000, duration: '804', kill: '10', assist: '20', death: '2', damage: '3000', heal: '11000', resist: '0' },
    { id: 'm2', map: '多拉多', result: '负', hero: '猎空', home: '1', away: '2', begin: 1797600000000, duration: '610', kill: '18', assist: '4', death: '6', damage: '9800', heal: '0', resist: '0' },
  ]
  matches[0].partyNames = [xss]
  matches[0].finalHit = '0'
  const htmlOutputs = [
    renderMainView({ account: { signedIn: true, name: xss, notice: '' }, current: profile, stack: [], profileError: '', favBusy: false }),
    renderMatchesSection({ matches, mode: 'sport', page: 1, pageEnd: false, listBusy: false, listError: '', filter: { result: 'all', hero: '' } }),
    renderMatchesSection({ matches: [], mode: 'sport', page: 1, pageEnd: false, listBusy: false, listError: '', filter: { result: 'all', hero: '' } }),
    renderMiniBody({ account: { signedIn: true }, current: profile, mode: 'sport', listBusy: false, favBusy: false }),
    renderLibraryView({ favorites: [profile.player], history: [profile.player] }, '1', ''),
    renderQuickListView({ favorites: [profile.player], history: [profile.player] }, '1'),
    renderSettingsBody({ signedIn: true, name: xss }, { theme: 'dark', mainKey: '', miniKey: '', exitOnClose: false }),
    renderLogsShell(),
    renderLogsContent({ entries: [{ session: 'a', step: 'diagnostics', result: 'cached', at: '2026-12-19T01:00:00Z' }], session: 'a' }, 'current').rowsHtml,
    renderScoreDialog({
      info: { map: '国王大道', result: '胜', home: '3', away: '2', duration: '804.4', team: [{ id: '1', name: xss, hero: '天使', rank: '钻石 2', kill: '5', assist: '20', death: '2', damage: '1000', heal: '12000', resist: '0', taken: '1000', received: '1000' }], enemy: [], bans: ['猎空'], enemyBans: [] },
      subjectId: '1',
      sortState: { key: 'heal', dir: 'desc' },
    }),
  ]

  for (const chunk of htmlOutputs) {
    assert.equal(/\sstyle="/i.test(chunk), false, '不得包含内联 style 属性以兼容 strict style-src')
    assert.equal(chunk.includes('<img src=x'), false, '必须转义 HTML 注入')
    assert.equal(chunk.includes('<b>备注</b>'), false, '备注必须转义')
  }

  // 常用英雄直接展示胜率，空态隐藏筛选栏，记分板呈现团队对比和排序
  assert.match(htmlOutputs[0], /62\.5%/)
  assert.match(htmlOutputs[1], /trendBar/)
  assert.match(htmlOutputs[1], /击杀 \/ 助攻 \/ 死亡<\/span><span[^>]*>最后一击<\/span><span[^>]*>伤害/)
  assert.match(htmlOutputs[1], /title="开黑队友 &lt;img/)
  assert.doesNotMatch(htmlOutputs[1], /matchFacts/)
  assert.deepEqual([...htmlOutputs[1].matchAll(/class="num finalHit"[^>]*>([^<]+)</g)].map(v => v[1]), ['0', '—'])
  assert.match(htmlOutputs[1], /13′24″/)
  assert.equal(htmlOutputs[2].includes('trendBar'), false)
  assert.match(htmlOutputs[9], /teamCompare/)
  assert.match(htmlOutputs[9], /aria-sort="descending"/)
  assert.match(copySummaryText(profile), /重装 钻石 2/)
  assert.equal(esc(`"'&<>`), '&quot;&#39;&amp;&lt;&gt;')
})

test('矢量段位盾徽、缩放手柄与多屏界面缩放选项无内联样式', () => {
  assert.deepEqual(Object.keys(SCALE_LABELS), ['auto', 'compact', 'standard', 'large'])
  for (const tier of ['unranked', 'bronze', 'silver', 'gold', 'platinum', 'emerald', 'diamond', 'master', 'grandmaster', 'champion']) {
    const svg = rankEmblem(tier)
    assert.match(svg, /^<svg class="emblemSvg"/)
    assert.equal(/\sstyle="/i.test(svg), false)
  }
  const grip = icon('resizeGrip')
  assert.match(grip, /^<svg/)
  const settings = renderSettingsBody({ signedIn: true, name: '北港#1234' }, { theme: 'dark', scale: 'large', mainKey: '', miniKey: '', exitOnClose: false })
  assert.match(settings, /id="selScale"/)
  assert.doesNotMatch(settings, /exitOnClose|收到托盘/)
})
