# 飞天小鱿 · 游戏百科维护说明

维护一位英雄时，先核对他是谁，再核对每个数值来自哪里。比如“狂鼠”的生日是 2 月 29 日，不能因为当前年份没有这一天就把它改成 3 月 1 日。遇到不同来源给出不同数值，先查适用玩法和更新时间，再决定是否修正。

## 国服技能与历史调整

2026 年 12 月 22 日核对。55 位英雄共 300 条武器、主动、被动和终极技能说明。165 个技能有 341 项改动节选，其中 324 项可以算单值差。覆盖范围是[2025 年 5 月](https://ow.blizzard.cn/news/patch-notes/live/2025/05/)、[2026 年 4 月](https://ow.blizzard.cn/news/patch-notes/live/2026/04/)、[8 月](https://ow.blizzard.cn/news/patch-notes/live/2026/08/)、[9 月](https://ow.blizzard.cn/news/patch-notes/live/2026/09/)、[10 月](https://ow.blizzard.cn/news/patch-notes/live/2026/10/)、[11 月](https://ow.blizzard.cn/news/patch-notes/live/2026/11/)和[12 月](https://ow.blizzard.cn/news/patch-notes/live/2026/12/)的部分公告。每个日期、模式、技能和调整项目算一项，多个项目可能来自同一次技能改动。

### 怎样补一条技能

1. 在[国服英雄页](https://ow.blizzard.cn/heroes/)确认可玩形态、名称和副职责。本次对照的[官网配置](https://ld5.res.netease.com/pc/zt/20241115153332/static/heroConfigs_2ad3a2fc.json)列出 285 项，文件名随官网构建变化。程序运行时不依赖这条带哈希的地址。拉玛刹的形态信息放在效果里，飞天猫的国服页面使用 `jetpackcat`。
2. 核对补丁里的重做和威能转入基础技能的记录。比如[4 月 15 日补丁](https://ow.blizzard.cn/news/patch-notes/live/2026/04/)确认天使的快速治疗和死神的恐怖扳机成为基础技能。用[新英雄介绍](https://ow.blizzard.cn/news/24246206/index.html)、[飞天猫设计回顾](https://ow.blizzard.cn/news/24265934/index.html)、[探奇机制说明](https://ow.blizzard.cn/news/24226732/index.html)等交叉确认官网列表未单列的机制。被动名称可对照[社区的被动技能索引](https://overwatch.huijiwiki.com/wiki/被动技能)。补录的 15 项也遵循按英雄分组的规则。
3. 在[技能表](../internal/knowledge/abilities.go)中用名单里的英文标识定位英雄。写清类别、可搜索的效果词、触发条件、作用对象和结束条件。数值随版本变化时放在带日期的调整表。基础技能、威能和角斗领域异能分开。别称只用于检索，不用来给英雄、战绩或补丁认定身份。
4. 在[国服调整表](../internal/knowledge/ability_history.go)中用同一英雄标识和完整技能名添加记录，新日期在前。保存日期、模式、属性、调整前、调整后和单位。先核对章节，再看改动行是否单独标了 5v5 或 6v6。没有明确区分时标“通用”，不能推定两个模式相同。百分比按原数记录，例如 40% 填 `40` 和 `%`，变为 30% 时差值为 −10 个百分点。多个弹跳数值保留顺序，机制变化保留文字，两者均不计算单一差值。
5. 新增条目后同步核对日期与计数，并检查[离线测试](../internal/knowledge/abilities_test.go)。在线联测只查表里已有的月份，复核英雄、技能、日期、模式和成对数值。多段值、相同数值对应的不同属性、原文单位及非数值改动仍需阅读原条目。

### 阅读和筛选

主窗顶栏的“百科”和“设置 → 常用功能 → 游戏百科”共用英雄列表。从详情返回时，列表会保留职责、搜索词和滚动位置。再按一次返回键，回到原来的主界面或设置页。从战绩里的常用英雄直达详情时，按一次返回键即可回到战绩。

输入“温斯顿 屏障发射器”或“安娜 睡针”会定位到相应条目。搜索效果词时按英雄显示结果，选中后优先展示匹配的技能。常用英文技能名先查本地补丁术语表。界面只在请求补丁时按月份联网，不会把检索内容发出去。

点历史表中的一行打开该月、模式和技能的改动。点“查本技能改动”则从最新月份开始。技能标题允许明确的主副攻击、被动或形态后缀，威能和异能提到某技能时不会算进该基础技能的调整。没有标题的修复条目需要明确且唯一的技能名，单字名还需要引号或括号。返回后保留技能和原滚动位置。

优先用当月在线公告或缓存。读取失败且没有当月在线缓存时，才按同月、技能、模式显示离线节选。线上成功但没有匹配结果时不补入本地条目。不能拿历史调整后的数值当成当前属性。刷新只更新在线资料，内置技能表和历史节选随程序构建更新。

## 在线资料与离线名单

| 来源 | 使用的字段 | 核对方法 |
| --- | --- | --- |
| [本地术语表](../internal/patchnotes/glossary.go)和[网易大神英雄字典](https://s.166.net/config/ds_ow/ow_hero_config.json) | 中文名、战绩里的英雄 GUID | 英文名按本地词表转换。调试时用中文全名在[本机字典](../internal/dashen/catalog.go)里反查英雄编号，重名或缺失时保留未匹配状态，不能拿地图编号补位。 |
| [Wikidata](https://www.wikidata.org/wiki/Wikidata:Data_access) | 实体编号 QID、英文名、修订号、生日月日 | 本机先有一份[离线快照](../internal/knowledge/heroes-cc0.json)。在线核对时按 QID 读取英雄，校验身份和修订，再按 [P3150](https://www.wikidata.org/wiki/Property:P3150) 指向的日期条目读月日。 |
| [Workshop.codes 英雄接口](https://workshop.codes/api/heroes.json) | 年龄、上线日期、生日、职责、子职责、是否支持角斗领域 | 用完整英文名匹配。只有生日缺失时才用这里的日期补上。同名但内容冲突时放弃匹配。 |
| [OverFast 英雄详情](https://overfast-api.tekrop.fr/heroes/winston?locale=zh-tw) | 职责、子职责、生命值、护甲、护盾、合计、技能、次级和主要威能、角斗领域异能 | 请求使用已知英雄的英文标识和 `locale=zh-tw`。整理文字时去掉网页标记，显示时转为简体。这些字段没有指明具体补丁或玩法，不能把它们标成某个历史赛季或特定 5v5、6v6 模式的数值。 |
| [国服官方补丁](https://ow.blizzard.cn/news/patch-notes/) | 日期、模式、技能、改动原文及其在公告中的位置 | 百科按需读取国服公告。先看英雄和技能标题，再匹配改动行。单独的“补丁”页还可切到[国际服](https://overwatch.blizzard.com/en-us/news/patch-notes/live/)，两边的日期和内容可能不同。 |

### 如何合并和去重

- **身份**　搜索可以只输入一部分名字。关联资料时，[匹配逻辑](../internal/knowledge/merge.go)要求规范化后的完整名称或标识唯一。不要用一段子串认定两个英雄相同。
- **生日与职责**　在线实体校验通过时用它的生日，缺失时再看工坊。在线读取失败时核对本地快照。职责优先采用 OverFast，其次是工坊，最后才用离线分组。取得异能列表时，角斗领域可用标记随之更新。
- **数值**　缺失和零分开。生命值、护甲、护盾全部已知时才能在本地相加。接口合计与三项之和冲突时不显示合计。资料来源没有版本维度时，不能根据一次改动倒推出完整历史数值。
- **技能与补丁**　技能在各自分组里按整理后的名称和说明共同去重。[补丁匹配](../internal/knowledge/changes.go)在同一公告、模式和技能下保留第一条相同改动。同日的不同公告、不同模式的同名技能都要保留。没有匹配结果只说明所读页面未检出记录。

副职责的中文名称按[国服副职责说明](https://ow.blizzard.cn/news/24243646/index.html)核对。在线副职责缺失且主职责未变时显示离线副职责。“在线介绍”在本机做繁简转换，个别用词可能与“技能百科”的国服名称不同。

### 哪些数据会刷新

[英雄资料](../internal/desktop/guide_refresh_windows.go)按来源记录成功时间。OverFast 的资料可复用 15 分钟，Wikidata 的单个实体和 Workshop.codes 的整份英雄列表各可复用 1 小时。切换英雄时只取消上一位英雄的专属请求，仍在读取的公共名单可以共用。各来源只在进程内缓存。读取失败会保留原值和原时间，自动重试至少等一分钟。手动点“重试失败项”只重读失败的来源。

[前台检查](../internal/desktop/public_refresh_windows.go)在打开页面、切回页面和窗口恢复时判断资料是否过期。停留时每分钟检查一次缓存时间，只更新当前页面需要的过期资料。最小化、隐藏和切到其他应用时暂停自动检查。翻译和战绩查询不会由此触发。

打开版本改动后才查国服公告。百科和[补丁页](../internal/desktop/patches_windows.go)共享最多 8 个月度页面，搜索词、模式和阅读位置各自独立。最新和手选当月默认复用 15 分钟，跨月后重新核对最新公告。历史月份可手动刷新。官网支持时，目录和公告正文分别发送条件请求，目录未变仍要核对正文。普通读取失败后保留旧内容，自动重试等一分钟。未找到公告时等 15 分钟。官网限流时同一来源手动重试也要等一分钟。另有一份独立的本机名称字典，它在刷新时会先读磁盘缓存，文件不足 24 小时就直接复用。

英雄列表与详情按需从[网易大神官方配置](https://s.166.net/config/ds_ow/ow_hero_config.json)读取头像。程序在本机匹配英雄全名和唯一编号，优先使用 `icon`，失败后尝试 `smallIconUrl`。只接受官方配置中指定路径的 HTTPS PNG，不跟随重定向。只请求可见卡片的图片，最多同时请求四张，缓存只留在内存中。配置有效期为 24 小时，也可点“刷新头像”主动检查。图片地址没变就复用，更新失败且编号仍匹配时保留旧头像，没有原图时显示职责图标。调试模式下可核对所用字段、英雄编号、索引和原图。

## 更新离线名单

2026 年 12 月 22 日的快照有 55 名可玩英雄。离线分组为重装 15 名、输出 24 名、支援 16 名。53 名有生日，堡垒和飞天猫留空。这个计数是本次快照的检查基准，增加英雄或调整职责后要重新核对。

1. 先确认候选角色可玩，再核对英文名和 QID。人物条目还可能包括故事角色。不能只凭同名、出现在背景故事中或被其他英雄提及就加入名单。
2. 对照[哈德逊的实体页](https://www.wikidata.org/wiki/Q142141609)和[同一实体的 JSON](https://www.wikidata.org/w/api.php?action=wbgetentities&format=json&ids=Q142141609&languages=en%7Cmul&props=info%7Clabels%7Cclaims)。确认条目是对应的 `item`，名称优先用 `labels.en.value`，没有时再看 `labels.mul.value`。记录 `lastrevid`，不要用读取时间替代修订号。
3. 读取生日时忽略废弃陈述，优先选首选等级，其次为普通等级。哈德逊的日期条目是 [Q2404](https://www.wikidata.org/wiki/Q2404)，对应 `03-14`。没有值就保留空字符串。同等级陈述互相矛盾时先人工核对，不凭编号、年龄或上线日期推算。
4. 更新 [heroes-cc0.json](../internal/knowledge/heroes-cc0.json)。每项只保留 `qid`、`english`、`birthday` 和字符串形式的 `revision`，以 UTF-8 无 BOM 保存。保留许可链接，将文件的 `date` 与 [wikidata.go](../internal/knowledge/wikidata.go) 的 `SnapshotDate` 同步改为核对日期。在线查询不会自动重写随包快照。
5. 在 `wikidata.go` 的 `roles` 中把每个英文标识放进唯一的职责组。核对 `heroSlug` 对空格、标点和重音的处理，尤其是 `jetpack-cat`、`soldier-76`、`dva`、`dmon`、`torbjorn` 和 `lucio`。按需在[本地词表](../internal/patchnotes/glossary.go)补充中文名。调整职责只改分组，不改 QID。
6. 复查新增、删除和改名的差异。确认没有重复 QID、重复标识、跨组重复、未分组条目或资料串到同名对象。核对完毕再同步 [TestWikidataRoster](../internal/knowledge/wikidata_test.go) 的人数、职责计数和缺失生日用例，重新构建程序。

## 权限和数据边界

[Wikidata 的许可说明](https://www.wikidata.org/wiki/Wikidata:Licensing)将结构化数据置于 CC0 下。这份快照只收录上述四个公开字段。网页正文、第三方图片、其他接口结果、中文词表和人工职责分组各有自己的来源，不能套用这份许可。

[Workshop.codes API 文档](https://workshop.codes/wiki/articles/workshopcodes-api)说明了查询方式，[服务条款第 8 条](https://workshop.codes/tos)限制未经明确许可使用站内内容训练 AI。[OverFast 服务说明](https://github.com/TeKrop/overfast-api)和[软件的 MIT 许可](https://github.com/TeKrop/overfast-api/blob/main/LICENSE)也不能代替对上游游戏资料的使用授权。

新增抓取、长期存储、向外部模型传输或重新分发前，逐项核对使用范围，参见[网易大神用户协议](https://m.ds.163.com/p/builtin/policy/agreement/)、[国服战网协议](https://legal.battlenet.com.cn/eula)和[暴雪国际站使用条款](https://www.blizzard.com/en-us/legal/511dbf9e-2b2d-4047-8243-4c5c65e0ebf1/terms-of-use-for-blizzard-s-websites)。不要把接口完整响应、整篇公告或第三方媒体打进英雄快照。

百科只使用公开的英雄标识和公开资料。不要把玩家昵称、战网编号、战绩、搜索词、登录令牌、Cookie、私人档案或原始请求日志放入请求、调试说明、测试样例或发行包。保留[公共请求](../internal/knowledge/public.go)的超时、大小限制、禁重定向和带项目联系地址的 User-Agent。

## 调试与验证

先在“设置”里点“立即退出”，再从程序目录启动调试实例。

```powershell
.\OWStats.exe --debug
```

点主窗顶部的“百科”，选择一位英雄，查看数据溯源。核对离线快照日期、在线修订、各来源读取时间、字段取舍和去重结果。读取失败时，检查旧值有没有被标成刚刚获取。调试开关只对本次启动有效，正常使用时退出后直接启动程序。

在仓库根目录使用 PowerShell 7 运行常规测试。保持在线联测开关关闭，避免常规测试依赖外部站点。

```powershell
go test -count=1 ./internal/knowledge ./internal/patchnotes ./internal/desktop
go vet ./internal/knowledge ./internal/desktop
```

联网核查改动节选时，单独启用下面的测试。测试按月份复用公告，结果只用于检查，不会改写随包资料。

```powershell
$previous = $env:OW_TEST_ABILITY_LIVE
try {
    $env:OW_TEST_ABILITY_LIVE = '1'
    go test -count=1 -v -run '^TestAbilityNumbersLive$' ./internal/knowledge
} finally {
    $env:OW_TEST_ABILITY_LIVE = $previous
}
```

需要确认 Wikidata 实际可用时，在能联网的环境里单独运行以下测试。它只读哈德逊、堡垒和狂鼠的公开条目及相关日期，分别用于核对多语言标签、未知生日和闰日。用完恢复原来的环境变量。

```powershell
$previous = $env:OW_TEST_WIKIDATA
try {
    $env:OW_TEST_WIKIDATA = '1'
    go test -count=1 -v -run '^TestWikidataLive$' ./internal/knowledge
} finally {
    $env:OW_TEST_WIKIDATA = $previous
}
```

联测通过后还要检查输出中的修订和生日。若上游已更正条目，先核实来源，再更新快照。设置环境变量 `OW_TEST_GUIDE_LIVE=1` 后运行 `go test -count=1 -v -run '^TestPortraitIndexLive$' ./internal/knowledge`，可以通过一次官方配置请求核对全名单的主图和备用图地址。完成后还原环境变量。

用断网、快速切换英雄、同名冲突、缺失分项和不同模式的模拟资料复查，确保旧响应不会覆盖当前选择。普通模式不应有“数据溯源”或“打开来源”入口。打开调试模式后分别测试“退出调试”和再次普通启动，确认旧请求完成时来源信息没有重新出现。
