# 01 · Catan Universe 调研报告

> 调研日期：2026-12-17。类型：CATAN 官方授权的数字版，iOS / Android / Steam（Windows、Mac）/ 浏览器同账号跨平台。证据来自三家商店页（介绍、评分、版本记录、用户评价）、catan.com 与 catanuniverse.com 官方页面、USM 新闻稿，以及后端服务商 Heroic Labs 的案例文章。Catan Universe 不开源，客户端也没有可读的公开文案包，所以本篇**没有代码证据**；凡是"它内部怎么实现"的说法，都是从版本说明和玩家描述反推的，单独标"推测"或"待核实"。玩家评价是个人陈述，只用来说明"玩家感受到了什么问题"，不当作事实本身。Steam 和 App Store 上不带年份的日期都指 2026 年。

## 1. 游戏与团队简介

Catan Universe 是 CATAN 的官方数字版，发行商是德国慕尼黑的 United Soft Media Verlag GmbH（USM），版权行写作 "© 2026 United Soft Media Verlag GmbH, Munich; Catan GmbH" [1]。catan.com 称它是 "The ultimate, digital multi-platform version of CATAN"，标注 1–6 人、45–90 分钟、10+ 岁，平台为 Windows / Mac / iOS / Android [7]。内容包括基础版、航海家、城市与骑士、特殊剧本包、Rise of the Inkas 和双人卡牌游戏 Rivals for CATAN [1][7]。官方宣称 "CATAN Universe uses the current official rules of the board game" [8]。

**开发方几经更换。** USM 新闻稿写明 "Catan Universe is developed by USM and the exozet games development studio in close collaboration with Klaus Teuber and Catan GmbH" [10]。Steam 页面底部仍写 "Developed by Exozet Potsdam GmbH"（© 2020），但开发者一栏现在是 "Client/Frontend: Endava / Backend: SuperNimbus" [3]。有资料说 Exozet 已并入 Endava，这一条只见于搜索摘要，待核实。新闻稿还说明，原来的 Catan / Catan HD 移动应用改名为 "Catan Classic"，不再更新内容，老用户可以把已购内容免费迁移到 Universe [10]。

**后端也换过一次。** Heroic Labs 的案例文章（2023-07-06）写道，Catan Universe 原本用 GameSparks，并在上面叠了大量自定义功能。GameSparks 宣布关停后，USM 在 2021 年夏天找 AWS 合作伙伴 SuperNimbus 做迁移，目标平台是 Nakama（托管在 Heroic Cloud）。迁移要在 9 个月内搬完 "10,000+ lines of code"，做法是加一层 shim，让旧代码基本照旧运行，再逐步换成原生 API [11]。App Store 2.2.10（2022-11-04）的更新说明对应这次切换："All existing accounts will be moved to our new server structure upon login" [1]。官网首页至今挂着公告 "Restrictions after backend platform change … Currently there are still limitations with some features"（公告没有日期）[8]。

**规模与口碑**（2026-12-17 抓取）：

| 渠道 | 评分 / 评价 | 其他 |
|---|---|---|
| App Store（美区） | 3.8 / 5，31K 个评分；策略类免费榜 #125 | 971.1 MB，最新 2.8.0（"1d ago"）[1] |
| Google Play | 3.0 / 5，86.9K 条评价（手机分项 3.1 / 78.6K） | 1M+ 下载，2026-12-08 更新 [2] |
| Steam | 英文评价 "Mixed"，11,847 条中 46% 好评；近 30 天 137 条中 49% 好评 | 2017-04-25 发售，免费游玩 + 内购 [3] |

Heroic Labs 的案例给出的移动端下载量是 "2,000,000+" [11]。USM 另有一款 Apple Arcade 版 "CATAN Arcade Edition" [1][15]，与 Universe 的关系本次没有查证，待核实。

**商业模式**：免费下载，用应用内货币 "CATAN Gold" 解锁内容 [9]。App Store 列出的金币包从 200 Gold / $2.99 到 3000 Gold / $26.99，共 6 档 [1]。免费内容包括：基础版只能和另外两名真人对战；对电脑的对局消耗 "Catan suns"，黄色太阳会自动恢复 [1][3]。

## 2. 它最出色的是什么、为什么好

**① 官方授权的完整规则，而且是全家桶。** 它是唯一能合法使用 CATAN 名称、美术和全部官方扩展的数字版，规则号称跟随现行官方规则书 [8]。FAQ 里可以看到它在规则细节上的权威性：5–6 人局官方用"两人共用一个回合"（Settler 1 / Settler 2）取代了 "Extraordinary Build Phase"，Universe 照此实现，并写出完整规则 [9]。航海家和城市与骑士可以叠加 [9]。一位用了 7 年的 App Store 用户写道 "Some of rules are different than the physical game but we like the changes and there aren't many of them"，但没有说具体是哪些规则 [1]。

**② 一个账号，四个平台，含离线对电脑。** "Play on all your devices with one account"，已购内容跟着账号走 [1][9]。对电脑的对局可以离线玩（"Games against AI can also be played in offline mode"）[9]，游戏内难度可选，联机模式按水平匹配 [9]。这是 Colonist 和 BGA 都没有的（它们都只在线）。

**③ 桌游质感的美术和横屏布局。** catan.com 说 "The authentic graphics of this true-to-the-original implementation bring a real gaming table feeling to your screen" [7]。玩家评价里，即使是差评也常承认 "It looks great" [6]。Google Play 上的截图都是横屏尺寸（图片地址参数为 1052×592，见第 5 节），说明它在手机上也是横屏。这与本项目"手机横屏"的硬性要求一致。

**④ 长期运营留下了一份"什么会坏"的清单。** 它在商店里运营了快 10 年，版本记录和差评几乎就是一份"数字版卡坦的事故清单"，这也是本篇对本项目最有价值的部分。按出现次数归纳如下（原文见第 4 节）：

| 问题 | 玩家怎么说 | 官方版本记录里的对应修复 |
|---|---|---|
| 掉线、重连死循环 | "Getting booted and stuck in loops" [4]；"endless rejoin loops with no option to cancel" [5] | 2.3.1 自动重登；2.7.2 重连 10 秒后出现 X 按钮可取消；2.8.0 "Better rejoining of running games after connection losses or switching apps" [1] |
| bot 卡死整局 | 和朋友加一个 AI，"It never moved … No clock" [5]；bot 发交易会重置自己的计时器，"stuck in a game for over an hour" [13] | 2.5.3 "Resolved A.I. related issues that could cause games to get stuck"；2.6.2 "Replacement AI more stable" [1] |
| bot 交易行为 | AI 对真人狂发交易 [5]；同一交易反复发 [5]；接受后又撤回、偏向和其他 AI 成交 [12] | 2.3.5 "The A.I. will now always wait for the answer to a trade request" [1] |
| 状态不同步 | 锁屏回来后 AI 交易窗"open … then immediately close"，无法回应 [1]；轮到自己时骰子按钮灰着点不了 [2] | 2.3.2 "replacement A.I, trade, resync" [1] |
| 好友 / 房间 | 邀请好友"Always get an error message"，半年只成功几次 [1] | 2.4.5、2.5.0、2.6.0 都在修 "Custom match lobbies" [1] |
| UI 与手机适配 | 手机版"like they just exported the windows build" [5]；最长路线横幅挡住 95% 屏幕 [6]；计时在走，掷骰按钮却 10 秒点不动 [6] | 2.7.0 新主菜单与房间 UI [1]，但有人批评这次改版"something no one asked for" [5] |
| 付费墙 | "Plot twist, it's not free" [5]；第 4 人必须拥有基础版 [5]；买了金币不到账 [1] | — |
| 骰子公平 | 怀疑 AI 靠骰子调难度 [4][6]；2026-02 默认开启 Balanced Dice 又被批"Dice randomness has been removed" [5] | 2.7.0 "Balanced Dice now default in Automatch" [1] |

这张表说明：**规则做对只是起点，真正决定口碑的是联机、重连和 bot 这些"规则之外"的服务端工作。** 本项目 v1 的范围正好集中在这里。

## 3. 对本项目的具体借鉴建议

> 原则：每条都对照 [docs/GAME-RULES.md](../docs/GAME-RULES.md) 的现有决策，标明是"验证"（Catan Universe 的教训支持现有决策）还是"建议修改"。建议修改的只写在本报告里，是否采纳由规则文档评审决定，本次不改 GAME-RULES.md。数值是起始建议，要真机实测再调。

1. **横屏移动端：横屏是对的，但要"为手机设计"，不能是 PC 界面缩小。**【验证 + 补充 UI 约束】Universe 在手机上也是横屏（第 5 节），验证了 GAME-RULES 开头"landscape-only on phones"的硬性要求。它被骂的点不在横竖屏，而在"移植感"：手机版像 Windows 版直接导出 [5]，按钮位置反直觉 [6]，成就 / 最长路线横幅挡住棋盘且不消失 [6]。对 UI 文档提三条约束：
   - 所有通知横幅（最长路线、最大军队、被抢等）不阻挡输入，最长显示 1.5 秒，可点穿，绝不覆盖手牌区和操作键。
   - 操作键固定在拇指区（横屏右下），不少于 44pt，每个阶段只把当前合法的动作点亮。
   - 设计评审拿 iPhone SE 级别的小屏横屏做基准，不拿平板或桌面。

2. **回合计时要给动画留余量。**【建议修改 GAME-RULES §3 服务端规则】玩家抱怨"计时在走，掷骰按钮却 10 秒按不了" [6]，原因很可能是客户端动画锁住输入，服务端计时却照走（推测）。建议加一条服务端规则：每个计时器从"服务端推送该状态"起算后，再加一个固定的动画宽限 `CATAN_ANIM_GRACE`（默认 1.5 s）。客户端任何动画不得超过这个宽限，超过部分可以跳过，不能锁输入。

3. **房间制联机：6 位房号 + 补 bot，不做好友系统。**【验证】Universe 的好友邀请和自定义房间反复出问题，十多个版本都在修 [1]。本项目沿用 monopoly 的 6 位房号，不做好友列表、公会、大厅，正好避开这片最容易出错的区域。补两条：
   - **座位不设门槛。** Universe 的第 4 人必须拥有基础版才能入座 [5]，玩家完全看不懂规则。我们的房间里，任何持有房号、通过验签的用户都可以坐任意空位，开局时剩余空位由 bot 补齐（GAME-RULES §1："Each seat is a human or a bot"）。
   - **房间设置记在本机。** Universe 2.7.5 修了"人数滑块记不住"[1]。我们把房主上次的 `max_rounds` 等设置存在客户端本地，建房时预填，不上传服务端。

4. **bot 补位：bot 不发起交易，这条决策要坚持。**【验证 GAME-RULES §6.2】Universe 关于 bot 的差评有一半和交易有关：对真人狂发报价 [5]、反复发同一交易 [5]、接受后撤回 [12]、bot 发交易会重置自己的计时导致整局卡死 [13]。GAME-RULES 已规定 "Bots never counter in v1, **and bots never propose**"，bot 只回应 `accept` / `reject`。这一条把上面四类问题从根上排除了，不要因为"bot 太被动"而放开。其他 bot 质量建议：
   - **补位和接管用同一个 `bot.Decide`。** 有玩家反映 Universe 的 bot 单机时强、联机补位时弱 [1]（个人感受，待核实）。我们的开局补位、超时代打、离开接管三种场景只用一个纯函数（GAME-RULES §13），行为一致，也方便测试。
   - **不囤牌。** 有差评说 bot "hoard absurd amounts of resources" [5]。bot 在 `end_turn` 前，如果手牌 >7，就先用 4:1 / 港口兑换或建造把手牌降到 7 以下，降低被 7 点弃牌的风险。
   - **强盗目标规则写死并公开。** 有差评说 bot 总抢"最后放置第一个定居点的人" [5]（玩家观察，待核实）。我们的 bot 放强盗规则写进 bot 文档：挡公开分最高的对手，平局按回合顺序取最早的座位。规则确定、可复现，也就没有"针对我"的疑虑。
   - **CI 跑全 bot 对局。** 4 个座位全是 bot、跑 1000 个种子，每局都必须在 `max_rounds` 内到达 `game_over`，用来防"bot 卡死整局"（与 04 报告第 3 条的建议相同）。

5. **bot 决策必须有看门狗。**【建议修改 GAME-RULES §3 服务端规则】"It never moved … No clock. No mercy. No escape." [5] 这条差评有 100 多人点"有帮助"，说明 bot 卡住是最伤体验的故障。GAME-RULES 已有 `CATAN_BOT_DELAY`，但没有规定 bot **不出手**时怎么办。建议加一条：服务端对每次 `bot.Decide` 设截止时间 `CATAN_BOT_DEADLINE`（默认 3 s）。超时、panic，或者返回的动作被引擎拒绝时，改用一个保证合法的兜底动作：`main` → `end_turn`，交易回应 → `reject`，`discard` → 按资源标准顺序弃牌，`move_robber` → 第一个合法地块。同时记一条告警日志。兜底动作也走引擎的同一套校验。

6. **断线恢复：重连后客户端要能完整还原"正在发生什么"。**【验证 GAME-RULES §11 + 建议补充视图字段】
   - **验证。** Universe 的"锁屏回来交易窗一闪就关"[1]、"骰子按钮灰着"[2]，看起来都是客户端本地状态和服务端不一致（推测）。GAME-RULES §11 规定"Every `game.state` push carries the full view"，这正是解法：客户端不保留自己推导出的状态，每次都用服务端视图整体替换。
   - **建议修改 §11。** 视图里还要包含重连后渲染所需的"进行中"信息：①待处理的交易提案（条款、每个回应者的当前回应）；②当前计时器的截止时间 `deadline_at`（服务端时间戳），以及它属于哪个座位、哪个阶段；③本座位当前的合法动作种类（例如 `can_roll`、`must_discard: 4`），客户端按钮只看这个字段点亮。目前 §11 的表格里没有这三项。
   - **重连 UX。** Universe 到 2.7.2 才给重连加上"10 秒后可取消"[1]，之前玩家会卡在 "find running game" 循环里 [1]。建议：App 回到前台或网络恢复时自动重连，不弹窗；10 秒内没有拿到 `game.state`，就显示"重试 / 回到首页"两个按钮。回到首页不等于离开对局，座位继续按断线规则由 bot 代打，玩家仍可用房号回来。只有点"退出对局"并确认，才按 GAME-RULES §10 永久变成 bot。
   - **App 切后台按断线处理。** Universe 2.8.0 专门修了 "switching apps" 后的重连 [1]。手机上切到微信再切回来是常态，服务端不区分"切后台"和"断网"，都走同一条断线路径。

7. **交易 UX：显式确认是对的，但要给回合加一个硬上限。**【验证 §6.2 + 建议修改 §6.2 服务端规则】
   - **验证。** Universe 的交易被形容为"about as reliable as auckland bus services"[6]，具体表现是一方接受后另一方撤回、成交不兑现 [12]。GAME-RULES 的"提案 → 回应公开 → 发起人确认某个座位 → 服务端重校验双方手牌后一步换牌"把每一步都摆在明处，状态全在服务端，是对的。
   - **建议修改。** Universe 的 bot "发交易就重置计时" [13] 说明：任何"交易期间暂停回合计时"的设计，如果没有总上限，都可能把一个回合拖到无限长。GAME-RULES 现在是交易等待期间暂停回合计时，靠"每回合最多 5 个提案"兜底。按现有参数估算，最坏情况是 60 s + 5 ×（20 s 回应 + 20 s 确认）= 260 s。建议加一个回合墙钟硬上限 `CATAN_TURN_HARD_CAP`（默认 180 s，暂停也计入）。到点时，服务端取消待处理的提案，剩余部分由 `bot.Decide` 代打。这条只约束真人，因为 bot 不发起交易。
   - **防"偷换条款"。** 确认面板用大号资源图标并排显示"你给出 / 你得到"，条款变动（比如对方改成还价）时高亮变化的数量（04 报告第 4 节也提到"假交易"把戏）。

8. **强盗 UX：不加"友好强盗"，把信息摆清楚。**【验证 §5、§12】Universe 有 "safe bandits" 一类的选项，近期差评里有人抱怨第一次放强盗后被其他玩家联合针对 [4]。这类社交摩擦靠房规解决不了，GAME-RULES §12 把 friendly robber 列为 v1 不做，保持不变。我们能做的是把信息摆清楚：选地块时高亮"将阻挡的点数 + 受影响的玩家"，选人时显示每人手牌数，日志公开"谁抢了谁"（被抢的资源按 §11 只给双方看）。`CATAN_ROBBER_TIMEOUT` 20 s 维持不变。

9. **新手引导：练习对局不设限，引导放进真实对局。**【GAME-RULES 未涉及，属 UI 文档范围】Universe 的教程是一段 "Arrival on Catan" 任务，同时用来解锁内容 [1][9]；和电脑对打要消耗会恢复的 "Catan suns" [1]；有好评也说"the tutorial can be intimidating with how the wording is" [6]。对本项目：
   - 和 bot 的练习局不限次数、不设门槛：建房时把 3 个空位全补 bot 就是练习局。
   - 不做独立的长教程。真实对局里第一次遇到某个阶段（初始放置、第一次 7、第一次交易）时，弹一条一句话的提示，点一下关闭；本机记住已经看过，不再弹。
   - 文案短句化，每条不超过 20 个汉字。

10. **回合节奏与骰子：60 秒固定计时不变，骰子保持真随机，并且让玩家看得见。**【验证 §3、§12、§13】Universe 的差评同时出现两种骰子抱怨：一种是怀疑 AI 靠骰子作弊 [4][6]；另一种是 2026-02 默认开启 Balanced Dice 后，有人批评"随机性被拿掉了"[5]。说明无论怎么调，玩家都会怀疑骰子。GAME-RULES 的做法是骰子由服务端 `crypto/rand` 生成并作为动作数据记录（§13），v1 不做 balanced dice（§12），而且 bot 只能看到自己座位的视图（§13）。这几条直接回应了"AI 靠骰子作弊"的怀疑，应该保持。建议在结算页加一张 2–12 的掷骰次数柱状图，把公平性摆到台面上，成本很低。60 s 回合、30 s 初始放置、20 s 弃牌 / 强盗 / 交易回应这些计时都不变，Universe 没有提供能推翻它们的证据。

11. **付费与范围：不做内容墙，范围只做基础版。**【验证 §12】Universe 差评里最常见的一类是"说是免费，其实不是"[5]，以及金币面额和内容价格对不上 [5]。本项目是个人作品，不收费，也就没有这类问题。另一方面，Universe 有六七套扩展和剧本，版本记录里反复出现"剧本人数不对""地图加载错误"之类的修复 [1]。GAME-RULES §12 只做 3–4 人基础版，不做任何扩展，这个范围控制是对的。

**汇总：**

| 主题 | 结论 | 对应 GAME-RULES |
|---|---|---|
| 横屏 | 验证；补 UI 约束（横幅可点穿、拇指区操作键） | 开头硬性要求 |
| 动画宽限 | **建议修改**：新增 `CATAN_ANIM_GRACE` | §3 服务端规则 |
| 房间 / 座位 | 验证：房号制，座位无门槛 | §1 |
| bot 不发起交易 | 验证，坚持 | §6.2 |
| bot 看门狗 | **建议修改**：新增 `CATAN_BOT_DEADLINE` + 兜底动作 | §3 服务端规则 |
| 断线恢复 | 验证全量视图；**建议修改**：视图加待处理提案、`deadline_at`、合法动作 | §11 |
| 回合硬上限 | **建议修改**：新增 `CATAN_TURN_HARD_CAP` | §6.2 服务端规则 |
| 强盗 | 验证：不做友好强盗 | §5、§12 |
| 骰子 | 验证：真随机；建议结算页加骰子分布图（UI） | §12、§13 |
| 范围 / 付费 | 验证：只做基础版，不收费 | §12 |

## 4. 证据素材

本篇没有代码片段，下面都是一手资料原文。

### 4.1 官方页面

- catan.com："The ultimate, digital multi-platform version of CATAN."；"Play CATAN anytime and anywhere: the original board game, the card game (Rivals for CATAN), and the most important extensions in one app!"；"The authentic graphics of this true-to-the-original implementation bring a real gaming table feeling to your screen." [7]
- catanuniverse.com 首页："CATAN Universe uses the current official rules of the board game."；"Play online against your friends anywhere in the world or challenge the strong computer opponents in an offline game." [8]
- 同页公告："Restrictions after backend platform change, updates … Currently there are still limitations with some features. We are still working hard to fix remaining bugs." [8]
- FAQ："CATAN Universe can be downloaded and played for free. You can unlock the expansions, the base game, the Rise of the Inkas and Rivals for CATAN by purchasing CATAN Gold."；"In every game there is an optional tutorial. The "Arrival in CATAN" quest introduces you to the different aspects of CATAN Universe."；"In the setup of a game, you can select the level of difficulty for the NPCs. In the online multiplayer mode, you take on other players who are of roughly the same level as you."；"Yes. Games against AI can also be played in offline mode." [9]
- FAQ（5–6 人规则）："The following rules officially replace the "Extraordinary Build Phase." Now, two players will "share" a turn (identified as Settler 1 and Settler 2)." [9]
- FAQ 指向的多人模式说明帖 https://forum.catanuniverse.com/topic/781/free-auto-custom-match-was-ist-das 抓取时返回 404，Free / Auto / Custom 三种模式的具体区别待核实 [9]。

### 4.2 商店介绍与内购

- App Store / Google Play 介绍："Basic game free matches against two other human players"；"You can use Catan suns to play against the computer. Your yellow suns recharge on their own."；"Get started very easily with the comprehensive tutorial." [1][2]
- Steam 介绍："Catan Universe uses an in-game currency called "Catan Gold". You can unlock expansions using Catan Gold for unlimited play time." [3]
- App Store 内购：200 Gold $2.99、300 Gold $3.99、500 Gold $4.99、900 Gold $7.99、1700 Gold $14.99、3000 Gold $26.99 [1]。
- USM 新闻稿："The app is free and the base board game can be played against two players without registering … Scrolls can also be used to access add-ons and other gaming content for a limited time. The whole base game and all the add-ons are also available as one-off in-app purchases." [10]

### 4.3 版本记录（App Store，节选）[1]

- 2.8.0（2026-12-16 前后）："Reworked server connection for more stability and reliability across the whole game"；"Better rejoining of running games after connection losses or switching apps"；"Preparations for the block list in matchmaking (turned off for now)"
- 2.7.5（07-20）："Numerous fixes for wrong player counts and incorrectly loaded maps in 3-4 and 5-6 player matches."；"The player count slider now reliably remembers your selection"
- 2.7.2（03-02）："Added X button after 10s when reconnecting to running games to cancel. Restart app if not redirected to main menu."
- 2.7.0（02-04）："New main menu UI; redesigned single & multiplayer setup; new custom match lobby; friend & block lists. Faster entry for new CATANIANS. Balanced Dice now default in Automatch."
- 2.6.3（2025-09-04）："Fixed: … auto match start and stop and stuck matches, end turn and report dialog issues"
- 2.6.2（2025-07-02）："Replacement AI more stable"
- 2.5.3（2024-11-27）："Numerous fixes for issues that could cause users to get stuck in a "find running game" loop."；"Resolved A.I. related issues that could cause games to get stuck."
- 2.4.0（2024-02-29）："Reverting back to an older version of the game We are sorry for the inconveniences"
- 2.3.5（2023-10-02）："The A.I. will now always wait for the answer to a trade request in single player games before continuing"
- 2.3.2（2023-04-19）："More improvements for multiplayer reliability (replacement A.I, trade, resync)"
- 2.3.1（2023-02-13）："The App now remembers the users' password and will automatically log in after disconnects from the server or after the App was closed."
- 2.2.10（2022-11-04）："CATAN UNIVERSE BACKEND CHANGE: All existing accounts will be moved to our new server structure upon login."

### 4.4 玩家评价原文

App Store（美区，"Ratings & Reviews" 首屏）[1]：
- 《Trades stop working until game is restarted after iPad screen locks》："whenever I would reopen the iPad and start playing again, the computer AI would open trade windows but then immediately close them again, not allowing me to respond."；"why not try to reconnect after 5 seconds of it being down or something like that?"
- 《Just needs one thing》："The AI robot difficulty, when you're playing solo (on master mode) is pretty decent. When you're playing with others and have to add a master robot, they're difficulty level significantly decreases even on master mode"
- 《Purchased Gold not showing up》："I paid $27 for 3,000 Gold … and my Gold balance never changed."；"I am still restricted to playing a lousy 1 game per 12 hours"
- 《Great game, horrible developers.》："it's almost impossible to set up the game to play with your family/friends online. Always get an error message when trying to invite a friend from your friend list."；"If you want to play with family/friends online, do yourself a favor and try Colonist io."

Google Play（首屏三条）[2]：
- "playing a game renders no game board, or other players, in both online or solo modes … not sure why solo mode would need server connection anyways."
- "It's my turn, and it tells me to roll the dice, but the dice icon is just gray and it won't let me click on it."
- "Game frequently freezes and does not run well. often you will be booted from the game and will be unable to reenter successfully."

Steam 差评，按时间倒序（English，"Most Recent"）[4]：
- ParabellumAoD（12-15）："does not save your settings between logins and is often offline for either server maintenance or because they are "at capacity"."
- mabry7331（12-14）："the game's AI dynamics tries to level the playing field through dice manipulation."（玩家推测，不是事实）
- KiseL0_Zele（12-14）：第一次掷出 7 放了强盗后，其他人"decide to play 2vs1 or 3 vs 1 and telling you that this is because we play with safe bandits"
- ~BP~（12-12，7,608.7 小时）："Getting booted and stuck in loops is only two of the bigest problems. Blocking players doesn't work either."
- Don-J-Kamina（12-12）："the bots often bug out the turn order and causes the rounds to just get stuck in one place"；"people will just disconnect randomly and when the bots come in they perpetuate their usual bugs."
- Florf（12-08）："Online with a friend and a bot doesn't work. The bot will eventually freeze on its turn ruining the game. No rejoining the lobby."

Steam 差评，最有帮助（English，"Most Helpful (All Time)"）[5]：
- Wilde Silas（2020-05-02，303 人认为有帮助）：第 4 人必须拥有基础版；"The AI will not barter resources 90% of the time if initiated by a live player. On the AI's turn, it bombards players with barter offers multiple times to the point of irritation."
- TheMirzael（2022-10-25）："the mobile versions are not that easy to work with (its like they just exported the windows build of the game for mobile)"
- Sophie 🌸（2025-08-31，111 人认为有帮助）："I wanted to play with one friend. Simple. Pure. But the game demanded a third. An AI. We let it in. It never moved. … No clock. No mercy. No escape."
- Vague（02-05，2.7.0 之后）："Bots remain extremely buggy, with infinite turn timers that often crash games"；"Bots repeatedly offer the same trade over and over"；"Bots frequently hoard absurd amounts of resources"；"Bots disproportionately target the player who most recently placed their first settlement"；"New connectivity issues cause players to be stuck in endless rejoin loops with no option to cancel"；"Players are often disconnected right at the start of matches"；"Dice randomness has been removed"
- arara（04-10）："try to launch an offline game with bots only to find out that you need to spend "currency" to start a game"
- 54gient（2020-09-13）：逐项列出各内容的 Gold 价格与金币面额对不上。

Steam 好评，最有帮助（English）[6]：
- BinoMagnet（2018-06-21，539.6 小时）："It looks great by the way."；"the absense of a leaving penalty wich results in to many games with people leaving after playing 20+ minutes"
- Mooshka（2023-04-12）："every button is in literally the opposite place that you expect it to be"；"in-game card trading system about as reliable as auckland bus services"；"desperately trying to press roll because your extremely limited time is draining but the game wont let you for 10 seconds"；"the longest road banner is taking up 95% of the screen and wont go away"
- GreatWhite（2024-01-13，3,083 小时）："the AI difficulty is only controlled by giving the computer player better dice rolls and cards."（玩家推测，不是事实）
- degendanger（2019-06-23）："the UI can be tough to figure out, and the tutorial can be intimidating with how the wording is."
- FinalArrow（2020-03-22）：疫情初期 "a server issue that made registering and adding friends nearly impossible"，之后修好了；"overall if you like the game, this is probably the best way to play it online"

### 4.5 Steam 讨论区

- 《AI trading bug》（2020-11 起）："AI players greatly favor each other over human players in trades. Often, an AI player will offer a trade for a resource that only I have. When I accept, it counteroffers for 2:1 in my favor. When I accept that, it counteroffers 3:1 in my favor. When I accept that, it declines and goes to the next turn." [12]
- 《Multiplayer Bots wont end their turns》（2024-06-04）："one of the bots wont end their turn. When they offer a trade it resets the bots timer. it is increasingly more comon."；"other players wont leave the game and i dont wanna lose my Elo" [13]
- 《I paid for the game and here are my thoughts》（2018-03-26，已锁帖，100 条回复）："The game itself is great, but the number of bugs, the irresponsibility of devs team is huge." [14]
- 搜索摘要还提到一个帖子：玩家掉线后由 AI 接管，AI 发起交易却不完成，整局陷入无限交易循环。没能定位到原帖，待核实。

### 4.6 后端迁移（Heroic Labs 案例）[11]

- "A long-running title with over 9 years of development history in the current codebase, Catan Universe was previously using GameSparks, with a lot of custom build functionality on top of it"
- "Faced with the task of finding a new solution and migrating 10,000+ lines of code within a 9-month timeframe"
- "The result was the introduction of a shim-layer, which allowed the USM team to largely continue using their existing codebase."
- "helping with optimizing performance issues caused by the GameSparks shim"
- 说明：这是后端服务商自己发的案例文章，立场偏正面。它和 2022 年之后版本记录里大量的重连 / 同步修复是否有因果关系，本篇不下结论。对本项目的启示只有一条：联机状态机要放在自己完全掌控的服务端代码里（monopoly 的做法），不要叠在第三方游戏后端的兼容层上。

## 5. 截图与参考图

本节不下载、不提交任何图片，只给出链接和描述。图片版权归 USM / Catan GmbH 所有。

- **图 1–7：Google Play 截图。** 页面 [2] 共 21 张，实际是 7 张不同的图重复 3 次，例如：
  https://play-lh.googleusercontent.com/wTNlQMrtSmuPzGpo4JoRIHnpDefZERbbkxA9bcptqRJ-d5Zhm8Durk_wsQkzjGimT-KZ20KMJfJzJb42L6pQgg=w1052-h592 、
  https://play-lh.googleusercontent.com/44nETyXII4xnr-hi64sb7CZuxSOVT7Bc9lploxueoOXNm7ZxOEBZZdYT2QPQXrwhQoWqK-RP-pRJ_ysg5hIi=w1052-h592 、
  https://play-lh.googleusercontent.com/POPptmtLCbF3Cnol4yjF0GWqIL3GLSF5v7NoPo8W51GrMlsGP-SWEBmqIOzcJoKuLtOYz19wQZ_V7FfbE5tno80=w1052-h592 。
  地址里的尺寸参数是 1052×592（16:9 横向），据此判断商店截图是横屏。画面内容未逐一查看，待核实。
- **图 8：catan.com 上的界面截图。** https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen1.png 、https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen.png 、https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen3.png 、https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen4_DE.png （德文）、https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen6_DE.png （双人卡牌，德文）、https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen7.png （Rise of the Inkas），页面 [7]。画面未逐一查看。
- **图 9：Heroic Labs 案例里的对局截图。** https://heroiclabs.com/images/posts/2023/case-studies/usm/catan-gameplay_hu10858818655330303344.webp （图注 "Catan Universe gameplay"，页面 [11]）。画面未查看。
- **图 10：Steam 头图与宣传图。** https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/544730/header.jpg?t=1674123266 ，页面 [3]。
- **App Store 截图**：页面 [1] 抓取结果里只有占位图，没有拿到原图地址，待核实。

## 6. 参考资料

1. https://apps.apple.com/us/app/catan-universe/id1220346113 （App Store 美区：介绍、评分、版本记录、内购、用户评价，2026-12-17 抓取）
2. https://play.google.com/store/apps/details?id=com.usm.catanuniverse&hl=en-US （Google Play：评分、下载量、截图、用户评价，同日抓取）
3. https://store.steampowered.com/app/544730/Catan_Universe/ （Steam 商店页：开发 / 发行信息、评价汇总，同日抓取）
4. https://steamcommunity.com/app/544730/negativereviews/?browsefilter=mostrecent&filterLanguage=english （Steam 差评，按时间排序）
5. https://steamcommunity.com/app/544730/negativereviews/?browsefilter=toprated&filterLanguage=english （Steam 差评，最有帮助）
6. https://steamcommunity.com/app/544730/positivereviews/?browsefilter=toprated&filterLanguage=english （Steam 好评，最有帮助）
7. https://www.catan.com/catan-universe （CATAN 官网 Catan Universe 专页）
8. https://catanuniverse.com/en （Catan Universe 官网首页，含后端切换公告）
9. https://catanuniverse.com/en/faq/ （Catan Universe 官方 FAQ）
10. https://www.usm.de/_files_media/mediathek/downloads/132/catan_universe_mobile_release_en.pdf （USM 新闻稿 "The Catan Universe goes mobile"，未标日期）
11. https://heroiclabs.com/blog/catan-case-study/ （Heroic Labs 案例：从 GameSparks 迁移到 Nakama，2023-07-06）
12. https://steamcommunity.com/app/544730/discussions/0/2997669078639061884 （Steam 讨论：AI trading bug）
13. https://steamcommunity.com/app/544730/discussions/0/4329727702246107056 （Steam 讨论：Multiplayer Bots wont end their turns，2024-06-04）
14. https://steamcommunity.com/app/544730/discussions/0/1698294337784307336 （Steam 讨论：I paid for the game and here are my thoughts，2018-03-26）
15. https://apps.apple.com/us/app/catan-arcade-edition/id6753164530 （USM 的 Apple Arcade 版 CATAN，仅引用存在性）
