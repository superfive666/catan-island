# 02 · Colonist.io 调研报告

> 调研日期：2026-12-17。类型：网页 + 手机 App 的多人卡坦类游戏，交易和房间体验是本项目的主要对标对象。证据分两类：一是 Colonist 官方博客、帮助中心、规则页、App Store 页面原文；二是 colonist.io 公开下发的前端 JS 包和英文文案 JSON。后者是压缩后的客户端代码，只能说明客户端知道哪些设置项和提示文案，**不代表服务端的实际实现**。官方建议板 colonist.featureupvote.com 在抓取时返回 404，那部分内容只来自搜索摘要，一律标"待核实"。

## 1. 游戏与团队简介

Colonist 是一款浏览器里直接玩的卡坦类游戏，也上架了 iOS/Android App 和 Discord Activity [23][27][21]。官方博客的年度总结写道 "This is our 6th year live!"（2024 年总结，2025-01 发布）[2]。社区资料称它 2018 年创立、CEO 是 Goktug Yilmaz，这一条来自聚合站，待核实 [28]。联合创始人 Demiculus 在访谈里回忆，早期的扩容工作是 COVID 封锁期间由"just two guys"完成的，他把公司当前最重要的决定概括为专注移动端 [3]。2024 年团队有 11 名正式成员、8 名自由职业者，代码约 22.2 万行 TypeScript [2]。

规模（官方 2025 年总结）：年活跃玩家 3.6M，月活均值 501K，全年对局 60M，峰值同时在线 10.1K，手机端对局占全部对局的 65% [1]。2024 年总结里还写了"logging over 3,000,000 monthly Catan matches" [2]。商业模式是免费游玩，附带会员和单买扩展；免费用户看一段广告就能解锁排位赛 [31]。App Store 美区评分 4.5，共 4.5K 个评分，卖家为 Colonist LLC [21]。

## 2. 它最出色的是什么、为什么好

**① 交易面板贴近线下"喊价"。** 2023 年改版前，官方归纳了四个问题：看不清自己是给出还是收到资源、不知道怎么和银行交易、屏蔽（Embargo）入口不清楚、还价功能太弱 [4]。改版后，面板分成三段竖向布局，资源"往上是给出，往下是收到"；每位对手的状态（接受 / 拒绝 / 思考中）用头像图标实时显示；即使手里没有对方要的资源也能还价；其他人可以"插队"接同一个还价；还支持"1 羊换任意"这类开放式报价 [4]。客户端文案里对应的提示是 "{{playerUsername}} is thinking"、"accepted offer"、"rejected offer"、"Complete trade with {{playerUsername}}" [18]。线下桌面上"有人喊 no thanks、有人喊 I accept"的过程，就这样搬到了屏幕上。

**② 房间流程很短，设置一屏看完。** 玩家可以自己建房或进大厅的现成房间。房主设人数和速度，所有人勾选"I'm Ready"后由房主点 Start Game [14]。文案里有 "Add Bot"、房主踢人、"Kicking inactive host"，以及 "Changed room to private. Room is hidden from lobby. Invite friends" [18]。客户端代码里，"标准建房"默认私密、平衡骰子、友好强盗 [17 见 4.1]。

**③ 断线有明确规则，而且直接告诉所有人。** 有人断线时，日志会写 "{{playerUsername}} has disconnected. A bot will take over next turn unless {{playerUsername}} reconnects." [18]。反复挂机的人会被"permanently kicked from the game for being inactive" [18]。只剩自己一人时，会提示多少秒后判胜 [18]。中途退出会扣 Karma（信誉分），扣分自动执行、客服也不手动撤销 [19]。房间可以设 Karma 门槛，用来过滤常退出的玩家 [17 见 4.1][23]。

**④ 节奏可调，默认 60 秒。** 回合计时有 15/30/60/120/240 秒和 200 分钟几档，默认 60 秒 [17 见 4.2][18]。排位 4 人局用 60 秒，1v1 用 30 秒，Rush 用 5 秒 [5][6]。2020 年的计时更新给放强盗、选择抢谁、弃牌单独设了短计时，Normal 档为 40 秒，掷骰为 20 秒 [7]。做 Rush 模式时，团队发现每 30 秒掷一次骰"painfully slow"，最后 5 秒档最受欢迎 [9]。Rush 模式里被拒的报价会立即消失，接不起的报价干脆不显示 [9]。

**⑤ 新手引导分层。** 新手引导有四层：
- Beginner Mode：每人开局自带两个定居点，先到 6 分获胜，分关卡逐步给目标，例如 "Trade 4 wool with the bank to get a grain"、"This is a bad trade! Reject it" [18]。
- 固定的 Tutorial 地图："Always the same tutorial map"、"Settlements pre-placed" [18]。
- 匹配等待时轮播小贴士，例如 "Development Cards can give you hidden Victory Points." [18]。
- 规则页带一段 6 分钟视频 [13]。

**⑥ 骰子公平性做成了可选项，并公开了算法。** "Balanced Dice" 的做法是用 36 张组合牌模拟两颗骰子，剩 12 张时重洗，连续掷出同一点数的概率降低 30% [11]。1v1 还会按"谁的回合"调整掷出 7 的概率，目标是双方各拿约 50% 的 7 [12]。帮助中心说明普通骰子就是 RNG，"There are no hidden algorithms to favor any player or team." [26]

**⑦ 它在手机上转向竖屏，和本项目相反。** 官方 2025-06 发文："landscape mode will be deprecated from mobile phones in the near future"，理由是竖屏对局"completed up to 30% faster"，且近 3 个月 92% 以上的手机对局是竖屏 [8]。App 1.1.5（2023-11-10）的更新说明是 "New portrait mode gameplay" [21]，帮助中心也确认无法切回旧的手机布局 [20]。本项目定为手机横屏专用，下文会说明 Colonist 横屏网页布局里哪些部分值得沿用，以及竖屏数据对我们意味着什么。

## 3. 对本项目的具体借鉴建议

1. **横屏三栏布局，按 Colonist 网页版排（横屏手机布局）。** Colonist 横屏网页版的结构是：棋盘居中，右侧一列从上到下是日志、聊天、银行余量、各玩家卡片，底部是自己的手牌和 5 个操作按钮，交易面板从棋盘右上角弹出（见图 1、图 2）。手机横屏建议这样排：棋盘占屏宽约 62%；右栏占 26%，只放 3 张对手卡片（头像、手牌数、发展卡数、公开分数、最长路/最大军队徽章）和一条可折叠的日志；底部 15% 高度放手牌和 4 个操作键（建造 / 交易 / 发展卡 / 结束回合），按键不小于 44pt。竖屏比横屏快 30% [8]，主要因为手牌、道路和聊天更容易看清，所以横屏要更省：去掉自由聊天，改成 6 个快捷表情；日志默认只显示最近 3 条。
2. **6 位房间号 + 准备 + 补 bot（房间制联机）。** 仿 Colonist 的房间流程 [14][18]：房主建房后得到 6 位房间号（沿用 monopoly 的做法）。座位列表上每个空位有 "加 bot" 按钮，开局时剩下的空位自动补 bot。所有真人点"准备"后，房主才能开始。房主 120 秒不操作就把房主转给下一位真人，对应 Colonist 的 "Kicking inactive host" [18]。房间只能用房间号进入，不进公共大厅，不需要额外做"私密"开关。房间号不是凭证：服务端仍按验签身份确定座位归属，不信客户端发来的座位号。
3. **bot 只分难度、不分速度，延迟固定（bot 补位）。** Colonist 客户端把 bot 难度映射到出手速度（Easy→Slow，Medium→Normal，Hard→Fast）；快速匹配里选 "Hard" 实际配的是 3 个 Medium bot [17 见 4.3]。我们只有 3–4 人，建议 bot 统一延迟 800 ms，与 monopoly 的 `MONOPOLY_BOT_DELAY` 一致；连续多步操作（例如建两条路）每步之间 400 ms。回应交易时额外随机 600–1500 ms，模拟"思考中"。随机数由服务端注入，引擎保持确定性。
4. **断线时广播"下回合由 bot 接管"（断线恢复）。** 照 Colonist 的文案给其他人一个确定的预期 [18]："X 已断线，若未重连，其回合将由 bot 代打"。轮到断线者时直接按 60 秒超时走，也就是 monopoly 现有的逻辑：超时由 `bot.Decide` 代打。重连后从下一个决策点交还控制权，每条 `game.state` 带完整视图实现自愈（monopoly 已这么做）。Colonist 有 `FastReconnect`、`RequestGameState` 两个客户端指令 [17 见 4.4]，说明它也是"重连后拉全量状态"。主动离开的人永久变 bot，这一点与 Colonist 的"离开者由 bot 替代"一致（社区描述，待核实 [24]）。不做 Karma 系统，但结算页标注"中途离开"。
5. **交易：一个提案、逐人状态、可还价、限次数（玩家交易 UI）。**
   - 提案面板采用 Colonist 的"上给下收"三段竖向布局 [4]：上段是我给出的牌，中段是箭头，下段是我想要的牌。横屏时面板从右栏左侧滑出，宽度约为屏宽 34%。
   - 每位对手头像旁显示 4 种状态，与 Colonist 的 Accepted / Rejected / PendingResponse / CounterOfferCreating 一一对应 [17 见 4.5]：✓ 接受、✕ 拒绝、… 思考中、✎ 还价中。还价单独成行，挂在原提案下面，提议者点某一行的"成交"完成交易，也可以整单取消。
   - 真人响应时限 15 秒，超时视为拒绝（我们的规则）。这 15 秒不额外加给当前玩家的回合时间。所有人都拒绝时提示"无人接受"并自动收起面板，对应 Colonist 的 `TradeRejectedByAll` 日志 [17]。
   - 设上限（R25）：每回合最多发起 5 个提案，同一提案不得重复发起，同时只能有 1 个进行中的提案。Colonist 有 "Too many active trades"、"Identical trade limit" 两条错误 [18]，说明它也设了这类上限。
   - 接不起的提案（手里没有对方要的牌），对该玩家的"接受"按钮置灰，但仍允许还价。Colonist 改版的出发点正是"没有该资源也能还价" [4]；Rush 模式则直接隐藏接不起的报价 [9]，那是为速度做的取舍，回合制不必照搬。
   - 防 bot 被刷：社区反映 Colonist 的 bot "几乎接受任何交易"，有人借此占便宜（待核实 [24]）。我们的 bot 只接受估值不吃亏的交易；对手公开分数 ≥8 时一律拒绝。估值在服务端确定性计算。
6. **强盗：预览高亮 + 无人可抢自动处理（强盗 UX）。** Colonist 页面配置里有 `isRobberPlacementPreviewEnabled`，客户端有 `RobberOrPiratePlacementPreview` 指令 [16][17 见 4.4]。由此推测它会向其他人实时显示强盗准备放到哪里（具体表现待核实）。建议：拖动强盗时，目标地块高亮 + 显示该地块的点数和受影响的玩家头像，松手后弹出"选择抢谁"，只列出有手牌的玩家。没有可抢的人时直接跳过，日志写"无人可抢"，对应 Colonist 的 "automatically moved: no one could be robbed" [18]。放强盗和选人共用 20 秒子计时（Colonist Fast 档为 20 秒、Normal 档为 40 秒 [7]）。超时由 bot 决定位置，服务端注入抢牌的随机下标。"友好强盗"（不能抢 3 分以下的玩家）[18] 作为可选房规，默认关闭。
7. **7 点同时弃牌：一个面板，全员并行（弃牌）。** Colonist 的 Rush FAQ 写道，7 点后"while discards occur"所有人都要等 [10]。我们是同时弃牌：每个手牌超过 7 张的人同时弹出弃牌面板，显示"还需弃 N 张"。子计时 20 秒，超时由服务端按 bot 策略代弃。不需要弃牌的人看到"等待 X、Y 弃牌"。
8. **隐藏分数：别人只看到公开分，自己看到"公开 + 隐藏"（隐藏 VP 卡）。** Colonist 规则页写道："+1 Point cards are revealed once you reach 10 points." [13]；结算页单列 "Points from VP cards" [18]。截图里每位玩家卡片上只显示发展卡张数（"?" 卡背）和分数徽章（图 1）。自己的分数是否包含隐藏分，本次没能确认，待核实。建议：对手卡片显示公开分；自己的卡片显示"公开分 + 隐藏分"，隐藏分用小号虚线描边，例如"7 (+1)"。达到胜利分时服务端立即判胜，并播放 1.5 秒的翻牌动画揭示所有 VP 卡。服务端只把隐藏分下发给本人（视图按座位裁剪）。
9. **新手引导：先做"固定地图 + 关卡目标"（新手教程）。** Colonist 的 Beginner Mode 是固定地图、预放定居点、先到 4–6 分获胜、每步给一个目标 [18]。建议首版做 1 关：固定地图、2 个 bot，按"放路 → 掷骰 → 和银行交易 → 和 bot 交易（bot 必定接受）→ 建城 → 放强盗"给出 7 个目标，约 5 分钟打完。之后在匹配等待和 bot 思考期间轮播 1 条小贴士，每条显示 6 秒。
10. **回合节奏：沿用 60 秒，分阶段子计时（与 monopoly 对比）。** Colonist 的默认值和排位 4 人局都是 60 秒 [5][17]，和 monopoly 的 `MONOPOLY_TURN_TIMEOUT=60s` 一致，可以直接沿用。区别在于卡坦一回合里有多个"等别人"的阶段，建议单独计时：掷骰 15 秒，主行动 60 秒，交易响应 15 秒，放强盗和选人 20 秒，弃牌 20 秒（同时进行），开局放置每步 30 秒。bot 延迟 800 ms 不变。Colonist 的 Rush 实验说明"每 30 秒一次骰子"已经让人觉得慢 [9]，所以全 bot 局（只剩 1 个真人）可以把 bot 延迟降到 500 ms。

## 4. 证据素材

### 4.1 建房默认值（客户端代码）

文件 https://cdn.colonist.io/dist/js/shared.07a1520e224f36377c89.js （2026-12-17 抓取，页面配置 `versionNumber= 334`；压缩为单行，以下用字符偏移定位）。偏移 375749 起：

```js
static getGameSettingsForStandardRoom(e){const t=new l.KN(e,l.Cz.CreatedRoomGame);return t.privateGame=!0,t.diceSetting=l.ZP.Balanced,t.friendlyRobber=!0,t}
...
static beginnerMode(e,t=re.eT.Level1){const s=new l.KN(e,l.Cz.BeginnerMode);return s.botSpeed=l.K4.Normal,s.gameSpeed=l.ro.Base12000s,...}
...
static matchmakingClassic4P(){...e.mapSetting=l.Qy.Classic4P,e.diceSetting=l.ZP.Random,e.hideBankCards=!0,e.gameSpeed=l.ro.Base60s,e.botSpeed=l.K4.Fast,e}
static matchmakingClassic1v1(){...e.maxPlayers=2,...e.diceSetting=l.ZP.Balanced,e.hideBankCards=!0,e.gameSpeed=l.ro.Base30s,e.friendlyRobber=!0,e.victoryPointsToWin=15,e.cardDiscardLimit=9,e}
```

说明：自建房默认私密、平衡骰子、友好强盗；快速匹配的 4 人局用随机骰子、60 秒；1v1 用平衡骰子、30 秒、15 分获胜；新手模式的计时是 200 分钟，相当于不计时。

### 4.2 全局默认与计时档位

同一文件，偏移约 85000：

```js
l.DEFAULT_CARD_DISCARD_LIMIT=7,l.MAX_CARD_DISCARD_LIMIT=20,l.MIN_PLAYER_COUNT=1,l.DEFAULT_PLAYER_COUNT=4,l.MAX_PLAYER_COUNT=8,l.DEFAULT_GAME_SPEED_SETTING=i.ro.Base60s,l.DEFAULT_BOT_SPEED_SETTING=i.K4.Normal,l.DEFAULT_HIDE_BANK_CARDS=!1,l.DEFAULT_FRIENDLY_ROBBER=!1,...
```

偏移 455468 起（计时档位枚举）：

```js
e[e.Base30s=0]="Base30s",e[e.Base60s=1]="Base60s",e[e.Base120s=2]="Base120s",e[e.Base240s=3]="Base240s",e[e.Base12000s=4]="Base12000s",e[e.Rush5s=5]="Rush5s",...,e[e.Base15s=10]="Base15s"
```

骰子枚举（偏移 456583 附近）只有 `Random=0`、`Balanced=1` 和两个测试值，**没有棋盘平衡相关的枚举**。

### 4.3 bot 难度与速度映射

同一文件，偏移约 375450：

```js
const ae={[l.R1.BotEasy]:[l.R1.BotEasy,l.R1.BotEasy,l.R1.BotEasy],[l.R1.BotMedium]:[l.R1.BotMedium,l.R1.BotEasy,l.R1.BotEasy],[l.R1.BotHard]:[l.R1.BotMedium,l.R1.BotMedium,l.R1.BotMedium]},oe={[l.R1.BotEasy]:l.K4.Slow,[l.R1.BotMedium]:l.K4.Normal,[l.R1.BotHard]:l.K4.Fast};
```

说明：快速匹配选 Medium 时配 1 个 Medium + 2 个 Easy，选 Hard 时配 3 个 Medium；`oe` 只在 Rush bot 局里用于把难度映射到 bot 速度（`getRushBotGameBotSpeed`）。Slow/Normal/Fast 各对应多少毫秒，客户端里没有，待核实。

### 4.4 断线、重连、强盗预览相关指令

同一文件，偏移 84728 附近（客户端→服务端指令枚举）：

```js
e[e.RequestGameState=67]="RequestGameState",e[e.NotifyBackendClientAutoReconnected=68]="NotifyBackendClientAutoReconnected",e[e.ReportPlayer=69]="ReportPlayer",e[e.FastReconnect=70]="FastReconnect",e[e.RobberOrPiratePlacementPreview=71]="RobberOrPiratePlacementPreview",e[e.SendMapPlayerSignal=72]="SendMapPlayerSignal"
```

偏移 503962 附近（日志事件枚举）：`TradeRejectedByAll=64`、`PlayerDisconnected=68`、`PlayerReconnected=69`、`DiscardBroadcast=70`。另外 https://colonist.io/faq 页面的内联配置里有 `isRobberPlacementPreviewEnabled= true,isMapPlayerSignalEnabled= true` [16]。

### 4.5 交易数据结构

同一文件，偏移 43933 附近：

```js
u=function(e){return e[e.PendingResponse=0]="PendingResponse",e[e.Accepted=1]="Accepted",e[e.Rejected=2]="Rejected",e[e.Embargoed=3]="Embargoed",e}({});
const m=i.Ikc({id:..., creator:..., offeredResources:..., wantedResources:..., counterOfferInResponseToTradeId:l.j.nullable().optional().readonly(), playersCreatingCounterOffer:..., playerResponses:..., forcedResponse:...}).strict()
```

偏移 220610 附近（UI 状态）：`Accept=0`、`Reject=1`、`CounterOfferCreating=2`、`CounterOfferCreatedOrCanceled=3`。

说明：每个提案按座位记录回应，还价是一个带 `counterOfferInResponseToTradeId` 的新提案；`playersCreatingCounterOffer` 让其他人看到"某人正在还价"。我们的 Go 引擎可以用同样的结构：`TradeOffer{ID, Creator, Give, Want, ParentID, Responses map[Seat]Resp}`。

### 4.6 客户端英文文案原文

来源 https://cdn.colonist.io/dist/locales/en_strings.ce7e67885007df478111.json [18]：

- `game.gameState.gameLogs.playerDisconnected`："{{playerUsername}} has disconnected. A bot will take over next turn unless {{playerUsername}} reconnects."
- `game.gameState.gameLogs.permanentlyKickedForGoingAFKTooManyTime`："{{playerName}} has been permanently kicked from the game for being inactive."
- `game.gameState.gameLogs.youAreLastPlayerYouWillWinIfOpponentDoesNotReconnect`："You are the last player remaining. You will be awarded the win in {{count}} seconds if your opponent does not reconnect."
- `popups.errors.newVersion.newVersionReleasedWarningLostConnection`："A new version was released. Please wait to auto-reconnect. If you refresh the page now you will not be able to re-join."
- `game.tooltips.tradeOfferPlayerPending`："{{playerUsername}} is thinking"
- `game.gameState.gameLogs.playerWantsToCounterOfferWith`："{{playerNameCreator}} proposed counter offer to {{playerNameOffered}}, offering {{offeredCardString}} for {{wantedCardString}}"
- `game.errors.tradeErrors`："Too many active trades"、"Identical trade limit"、"Original trade closed"、"Counter offers are disabled in Colonist Rush mode"
- `game.gameState.gameLogs.robberAutomaticallyMoved`："{{robberString}} automatically moved: no one could be robbed"
- `roomPage.options.friendlyRobber.description`："Can't rob players under 3 VPs"
- `roomPage.rules.ruleInformation.balancedDice.body`："Balanced resembles <b>ideal</b> rolls, turning this off will imitate <b>real dice</b> rolls"
- `colonistCommon.gameMaps.classic.4P.description`："19 tiles & 9 ports"
- `colonistCommon.gameMaps.classic.random4P.description`："Random numbers. The classic base map but with no fixed numbers, for endless replayability!"（去掉了 HTML 标签）
- `colonistCommon.gameModes.classicTutorial4P.body`："Always the same tutorial map"、"Settlements pre-placed"
- `homePage.matchmakingPopup.beginnerMode.explanation`："Each player starts with two settlements … First player to 6 Victory Points wins!"
- `game.beginnerMode.doNotAcceptTrade`："This is a bad trade! Reject it"
- `homePage.matchmakingTips.assumeLeaderVictoryPoint`："Development Cards can give you hidden Victory Points."
- `roomPage.notifications.roomChangedToPrivate`："Changed room to private. Room is hidden from lobby. Invite friends"

### 4.7 官方博客 / 帮助中心原文

- 交易改版（2023-08-14）："we picked a design with three vertical sections."；"the exchange of resources go up and down instead left and right."；"You can now see which player accepts the trade, rejects the trade, or is waiting to respond."；"Now, we're letting players counteroffer trades for all trades."；"we're letting players jump in on counteroffers."；"I can give one sheep for anything" [4]
- 同文："We explored more than 20 designs"；银行交易"we created over 50 different designs" [4]
- 竖屏（2025-06-25）："landscape mode will be deprecated from mobile phones in the near future"；"portrait games on mobile are completed up to 30% faster than landscape ones."；"Over 92% of Colonist mobile games in the past 3 months have been in portrait mode."；"it's easier to keep track of your hand, your roads, and the chat." [8]
- Rush 开发（2026-06-29）："Our starting point was rolling the dice every 30 seconds, but we noticed it felt painfully slow."；"Among the optional settings, 5s became by far the most popular speed."；"So we made rejected offers disappear immediately."；"If you don't own the resources required to accept an offer, we simply don't show it." [9]
- 计时（2020-07-01）：放强盗 / 选人 / 弃牌在 VeryFast/Fast/Normal/Slow 档分别为 10/20/40/80 秒，掷骰为 10/10/20/60 秒 [7]（表格数字由抓取工具转述，原图里的主回合计时未能读出，待核实）
- FAQ："4 Players: 10 points to win, 7 discard limit, 60s turn timer"；"1v1: 15 points to win, 9 discard limit, Friendly Robber, 30s turn timer" [5]
- 排位说明："Bank cards are hidden in all game modes."；"Before a player appears on the leaderboards, they need to play 10 placement games." [6]
- 平衡骰子（2025-05-27）："uses a single Dice Deck with reshuffling at 12 cards remaining"；"a 30% probability reduction of rolling the same number 2 times in a row" [11]
- 1v1 的 7（2024-02-01）："before each Balanced Dice roll, we fine-tune the probability of rolling a seven based on whose turn it is."；"Player's ELO or Rank does not affect the rolls." [12]
- Karma："Karma penalties from disconnecting (even due to a server update) are applied automatically" [19]
- 新手入门（2022-09-26）："As the host, you can set different options like the number of players or game speed."；"Once all players check the "I'm Ready" box, the host can press "Start Game" to begin." [14]
- 规则页："+1 Point cards are revealed once you reach 10 points." [13]；FAQ 博客："Victory Point development cards do not need to be revealed until the owner of the card has reached ten victory points and won." [29]
- 帮助中心："No, it is not possible to switch back to the old mobile layout in the Colonist.io app." [20]
- 评测（Swipe，Tom Rolfe）："Most games wrap in under 30 minutes"；"Portrait mode feels natural"；"Colonist is to Catan what Words With Friends was to Scrabble." [22]
- App Store 用户评论（Jack HaMm3r）："the bots play as team, all working against you instead of acting like real players" [21]

### 4.8 "平衡棋盘"（6/8 不相邻）的查证结果

- 官方资料里**没有找到** "6 和 8 不能相邻" 的棋盘选项。Colonist 的 "Balanced" 指的是骰子（Balanced Dice）[11][18]，客户端的骰子枚举只有 Random/Balanced [17 见 4.2]。英文文案 JSON 里搜索 "adjacent"、"6 and 8" 等关键词，只命中规则页的概率说明和 C&K 发明家卡"不能选 6、8、2、12"的限制 [18]。
- 棋盘相关的选项是地图：默认 "Base"（"19 tiles & 9 ports"）和 "Base Random"（"Random numbers … no fixed numbers"）[18]。从文案推测，Base 地图的数字是固定的；Base Random 生成时是否避免 6/8 相邻，待核实（地图在服务端生成，客户端看不到）。
- 2023 年交易改版截图里的 Base 地图上，红色的 6、8 没有相邻（见图 1、图 2；这是对单张截图的观察，不能当作规则）。
- 第三方生成器（catan.bunge.io）提供 "6 & 8 Can Touch" 开关，但与 Colonist 无关 [30]。
- 结论：本项目的"平衡版"（6/8 永不相邻）在 Colonist 那里找不到可以照搬的对应选项。建议在 Go 引擎里用"随机摆放 + 校验 + 重试"实现（种子由服务端注入，保证确定性），重试上限 200 次，超出时退回到官方固定数字布局。

## 5. 截图与参考图

本节不下载、不提交任何图片，只给出链接和描述。图片版权归 Colonist 所有。

- **图 1：交易面板，对手响应状态（横屏网页版）。** https://blog.colonist.io/content/images/2023/08/image-7.png （图注 "How to accept/edit/reject other Players' Trades"，页面 [4]）。棋盘居中，红色数字 6、8 和其他数字区分开。右上角两行报价：第一行是收到的报价，带 ✓ 接受、✎ 编辑（还价）、✕ 拒绝三个按钮；第二行是自己发出的报价，右侧 3 个对手头像分别带 ✓、✕、… 状态角标。右栏从上到下：日志（顶部系统提示 "Leavers will not receive a karma penalty"）、聊天、银行余量（每种资源 19 张，发展卡 25 张）、四名玩家卡片（发展卡数 "?"、分数徽章、骑士数、道路数）。底部是手牌和 5 个操作键，以及 "TupacShakur Turn 00:38" 回合计时条。
- **图 2：发起交易面板。** https://blog.colonist.io/content/images/2023/08/image-1.png （图注 "Finalized Design for How to Trade with Players"，页面 [4]）。左下角弹出面板：最上面一行是五种资源选择；中间分两行，"对手 ↓"是收到的牌，"我 ↑"是给出的牌；最下面是手牌。右侧是大号 ✓ 发出和 ✕ 取消按钮。
- **图 3：还价与开放式报价示意。** https://blog.colonist.io/content/images/2023/08/image-8.png （"Colonist Counteroffer Strategies"）、https://blog.colonist.io/content/images/2023/08/image-9.png （"Colonist Open-Ended/Wildcard Trading"），页面 [4]。只核对了图注，画面细节未逐一查看。
- **图 4：竖屏优先宣传图。** https://blog.colonist.io/content/images/size/w2000/2025/07/HQ-1.png （页面 [8]）。手机竖屏：顶部是资源条和 00:14 计时，下面是 "Special Build Phase" 横幅，再往下是 5 名玩家卡片分两列排布，棋盘缩在下半屏。这是 5–6 人 + 航海家的示例，可以看到竖屏下棋盘只占约一半高度。
- **图 5：Discord Activity 版截图。** https://blog.colonist.io/content/images/2023/12/Screenshot-2023-12-05-at-11.55.38-PM.png 等 5 张（页面 [27]），画面未逐一查看。
- **规则页图标（SVG）。** 例如 https://cdn.colonist.io/dist/assets/card_vp.672597308e3a8f1100ae.svg （VP 卡）、https://cdn.colonist.io/dist/assets/icon_robber.2b909f277d60f24633e8.svg （强盗），页面 [13]。

## 6. 参考资料

1. https://blog.colonist.io/colonist-io-2025-summary/ （Colonist.io 2025 Summary，2026-02-04）
2. https://blog.colonist.io/colonist-io-2024-summary/ （Colonist.io 2024 Summary，2025-01-19）
3. https://blog.colonist.io/interview-series-3-demiculus （联合创始人访谈，2022-12-30）
4. https://blog.colonist.io/improving-the-colonist-trade-system/ （交易系统改版，2023-08-14）
5. https://colonist.instantdocsbase.com/doc/faq （帮助中心 FAQ）
6. https://colonist.instantdocsbase.com/doc/how-does-the-ranked-system-work （排位说明）
7. https://blog.colonist.io/updated-timers/ （Better Timers & Longer Initial Build Phase，2020-07-01）
8. https://blog.colonist.io/why-colonist-is-going-portrait-on-mobile/ （竖屏优先，2025-06-25）
9. https://blog.colonist.io/colonist-rush-development/ （How we built Colonist Rush，2026-06-29）
10. https://blog.colonist.io/colonist-rush-faq/ （Colonist Rush FAQs）
11. https://blog.colonist.io/balanced-dice-designing/ （Designing Balanced Dice，2025-05-27）
12. https://blog.colonist.io/balancing-7s-on-1v1/ （Balancing 7's，2024-02-01）
13. https://colonist.io/catan-rules （官方规则页，含 6 分钟视频）
14. https://blog.colonist.io/colonist-101-how-to-play/ （Colonist 101，2022-09-26）
15. https://blog.colonist.io/settling-the-rules-of-catan/ （常被误解的规则，2021-04-16）
16. https://colonist.io/faq （页面 HTML 内联配置：`isRobberPlacementPreviewEnabled`、`onlineCount`、`gamesToday` 等）
17. https://cdn.colonist.io/dist/js/shared.07a1520e224f36377c89.js （公开前端 JS 包，2026-12-17 抓取，versionNumber 334）
18. https://cdn.colonist.io/dist/locales/en_strings.ce7e67885007df478111.json （公开英文文案 JSON，同日抓取）
19. https://colonist.instantdocsbase.com/doc/karma-penalty-server-update-disconnect （断线扣 Karma）
20. https://colonist.instantdocsbase.com/doc/switch-back-old-mobile-layout （无法切回旧手机布局）
21. https://apps.apple.com/us/app/id6444831129 （App Store：评分、版本记录、用户评论）
22. https://swipemag.app/colonist-review/ （Swipe 评测，Tom Rolfe，原 tapsmart.com 链接已 301 跳转到此）
23. https://blog.colonist.io/colonist-io-2023-summary/ （2023 Summary：iOS/Android App 上线、交易改版、房间 Karma 过滤）
24. https://colonist.featureupvote.com/suggestions/94247/bot-trading-onoff 、https://colonist.featureupvote.com/suggestions/72749/if-a-player-leaves-allow-a-human-to-replace-their-bot-after-3-rounds （官方建议板，抓取返回 404，内容仅来自搜索摘要：离开者由 bot 替代、bot 几乎接受任何交易。待核实）
25. https://blog.colonist.io/cheat-bots-in-colonist/ （外挂 bot 公告，2026-11-20）
26. https://colonist.instantdocsbase.com/doc/dice-rolls-fairness-explained （骰子公平性）
27. https://blog.colonist.io/play-colonist-on-discord/ （Discord Activity，2023-12-06）
28. https://himalayas.app/companies/colonist （聚合站：2018 年创立、CEO 姓名。非一手资料，待核实）
29. https://blog.colonist.io/catan-faq/ （Catan FAQ，2023-03-01）
30. https://catan.bunge.io/ （第三方卡坦棋盘生成器，非 Colonist，仅作对照）
31. https://blog.colonist.io/colonist-ranked-games-leaderboards-memberhip-system/ （排位与会员说明，2022-07-02："Free users will need to watch a short video advertisement to unlock ranked games."）
