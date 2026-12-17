# 04 · BoardGameArena 卡坦调研报告

> 调研日期：2026-12-17。BGA 是网页平台，不是手机横屏 App，本篇重点看它的**联机机制和规则流程**，不看画面风格。BGA Studio 开发文档是公开的，可以当作“同类服务端权威桌游引擎怎么设计”的一手资料；但 BGA Catan 这款游戏本身的代码不公开，涉及它内部实现的地方一律标“待核实”。BGA 的 bug 追踪页靠 JS 渲染，本次没法直接打开核对原文，用到的部分在证据里单独注明“搜索摘录”。

## 1. 游戏与团队简介

BGA（Board Game Arena）是浏览器桌游平台，同一张桌子可以选实时（real-time）或回合制异步（turn-based）两种玩法 [8][9]。CATAN 在 2022-06-22 以官方授权形式上线 BGA，属于付费会员（premium）游戏 [2][3]。BGA 公告感谢了 CATAN 团队和设计师 Klaus Teuber 的授权与协助，移植代码由 darhf 和 lordalx 完成 [2]。Catan 官网把它称作 "the 1:1 adaptation of the CATAN The Game and the Cities & Knights expansion" [4]。

游戏页（2026-12-17 抓取）的数据：3–4 人，平均时长 36 分钟，复杂度 2/5，策略/运气/互动 3/3/4，累计对局 **9 326 898** 局，发行商一栏原文写作 "Catan Studip"（页面拼写如此，应为 Catan Studio，待核实）[1]。2022 年 Catan 官网截图上同一位置显示的时长是 53 分钟 [4]。可选变体：基础版有 Easy Start 和 Friendly Robber，城市与骑士扩展有 Nasty Battles 和 Knight Errant [1][5]。

和本项目最相关的不是 Catan 的美术，而是 BGA 平台的三套机制：每人一个"思考时间"时钟（time bank）[6][7]，玩家离开后由 bot 接管的 **zombie 模式** [11]，以及区分"单人行动 / 多人同时行动 / 自动"的**状态机框架** [12][13]。

## 2. 它最出色的是什么、为什么好

**① 计时用"时间银行"，不用固定倒计时。** BGA 的时钟分两部分：初始时间（同时也是上限）和每步追加时间，官方举的例子是 "3mn + 45s / turn" [7]。时间可以攒，但不会超过初始值 [6]。BGA 后来改为按社区实际平均用时，给每款游戏单独算这两个数 [7]。和 monopoly 的固定 60 s 比，好处是简单回合（掷骰、没东西可建就结束）省下的时间可以留给难的回合（大额交易、抢最长道路）。超时以后不会马上惩罚：时钟变负只记一次 clock penalty，要由对手**主动**选择跳过这个人的回合，跳过一次后，这个人后面的回合全部自动跳过 [6]。设计思路写在文档里："If your opponent does not play and run out of time, this is always more interesting for you to try to make them rejoin the game than to punish them" [6]。

**② zombie 模式：人走了，局面继续。** 玩家主动退出，或因超时被踢，就变成 "zombie player"，这局的结果不再计入统计，剩下的人继续用 bot 打完 [11]。BGA 把 zombie 分成 4 级：0 级直接 pass，1 级随机合法动作，2 级贪心（只看眼前收益），3 级会规划或记牌；建议开发者至少做到 1–2 级 [11]。Catan 的例子写得很具体：0 级 "roll the dice and pass"；3 级 "accept trades only when they benefit the zombie player, instead of declining all trades" [11]。还有一条硬规定：zombie 代码不能结束游戏，"The zombie is there to allow the game to continue, not to end it." [11]。框架层面，除自动状态（GAME）外，每个状态都**必须**实现 `zombie` 函数 [12]；zombie 代码里不能调用"当前玩家"相关接口，因为 "there is no current player associated with the action" [11]。旧版文档还要求每个可行动状态声明 `zombiePass` 转移，缺了就会报 "Can't manage zombie player in this game state" [15]。BGA 后来把默认做法从 pass 改成随机："We now recommend making the zombie player playing randomly, instead of passing as a default." [16]

**③ 离开有代价，还看得见。** Karma（☯）是 0–100 的信誉值，新玩家 75，每打完一局 +1，中途离开 −10，屡犯 −20 [10]。被跳过回合的人除了排最后，还要多扣 10 ELO，并在信誉档案上记一次红色 "leave" [6]。对手按游戏进度比例拿分，所以对手跑了自己不会亏 [6]。BGA 称超过 98% 的对局正常结束 [9]，这个数字出自较早的 FAQ，现值待核实。头像旁的状态图标区分了三种情况：超时（clockalert）、"可能没注意到/可能网络有问题"（nonack），以及 zombie（"has left the game or been fired from the game"）[8]。

**④ 状态机分清"谁在行动"。** BGA 的状态只有四种类型：`ACTIVE_PLAYER`（一人行动）、`MULTIPLE_ACTIVE_PLAYER`（多人同时行动）、`PRIVATE`（多人状态里每人各自的私有子状态）、`GAME`（没人行动，自动处理规则）[12]。多人状态里，玩家可以在状态进行中被单独激活或取消激活；`setPlayerNonMultiactive` 把一个人设为非激活，**最后一个人完成时**自动转到下一状态 [13]。这正好对应 Catan 掷出 7 时大家同时弃牌。文档还给出了推荐结构："one multiactive state for the first phase, a pair of states (ACTIVE_PLAYER and GAME) for the second phase" [12]。每个状态有两条描述，`description` 给别人看，`descriptionMyTurn` 给行动者看，状态栏的提示语就从这里来 [12]。状态参数默认对所有人公开，私密数据必须放进 `_private`，按玩家单独下发 [12]。随机数统一走框架的 `bga_rand`："Use this framework function for dice rolls and other individual random choices." [13]

**⑤ Catan 的交易界面：广播报价，可配置何时收回控制权。** 截图里（图 1）的流程是：顶部状态栏 "Trade & Build phase: You must play or pass"，旁边有 Trade 和 Pass 两个按钮；左侧有单独的 Trade 按钮；玩家面板里有 "Configure trade alerts" 设置，当前选项是 "Until I change it, wait for all replies and always alert me on opponent proposal" [4]。一条功能请求的搜索摘录写到，发起人可以选在"第一个人回复时"或"所有人都回复后"拿回操作权，并希望能对还价单独选"接受 / 拒绝 / 继续等其他回复"[19]。社区里有两个现成的坑：一是有人反复发新报价拖延时间，还消耗对手的时钟；二是平台已有"自动拒绝交易"设置，可以只对本回合生效，也可以对整局生效 [18]。交易思考时间该扣谁的时钟，玩家之间也有争论 [18]。

**⑥ 规则帮助和新手变体。** BGA 每款游戏都有规则帮助页。Catan 页明确写了：掷出 7 时手牌 8 张及以上的玩家弃一半（向下取整），然后移动强盗，从相邻玩家处随机偷 1 张；VP 发展卡 "kept hidden until you have sufficent points to win"；在自己回合内达到 10 分（含 VP 卡）立即获胜 [5]。新手变体有两个：Easy Start 让玩家前 2 个回合掷出的 7 重掷；Friendly Robber 规定强盗不能放在只有 2 分的玩家的定居点旁边 [5]。游戏页把 "Learn" 和 "Play" 两个大按钮并排放（图 2）[4]，BGA 的上线公告里也附了教程链接 [2]。

## 3. 对本项目的具体借鉴建议

> 原则：引擎保持纯确定性，骰子和偷牌下标由服务端注入；所有计时、bot 接管都在引擎外的房间层完成，引擎只接收"某个座位做了某个动作"。下面的数字是建议的起始值，需要实测后再调。

1. **建房与入座（房间层）。** 沿用 6 位房号。房主是"桌管理员"，只有房主能点开始（同 BGA 实时桌 [8]）。开局前房主选一个"速度档"（快 / 标准 / 慢），房间页显示该档的预计时长，对应 BGA "check the game speed setting before the game starts" 的提示 [6]。空座在开局时补 bot，bot 头像角标显示"AI"。开局后不能再换座。座位顺序在开局时由服务端用注入的随机数确定，写进对局日志，以便回放。

2. **回合计时改成"时间银行"，不再是固定 60 s（对比 monopoly）。** monopoly 是每回合固定 `MONOPOLY_TURN_TIMEOUT=60s`，Catan 每回合用时差别很大（掷完骰没东西可建可能只要 3 s，大额交易可能要 90 s），固定值不合适。建议参照 BGA 的"初始值 = 上限 + 每步追加" [7]：
   - 标准档：每个座位初始 **90 s**（也是上限），每回合开始时追加 **30 s**，追加后不超过 90 s。快档 60 s / +20 s，慢档 150 s / +45 s。
   - 时间银行只扣**轮到自己的主回合**和**自己的初始布局**。弃牌、交易回复、偷牌选人这类子步骤各有独立的短时窗口（见第 4、5、6 条），不扣银行，避免 BGA 那种"用报价消耗对手时钟"的漏洞 [18]。
   - 银行耗尽时**不踢人**，由服务端对该座位调用 bot 的决策代打本回合剩余部分，状态和 monopoly 一样显示"托管中"。下回合该座位只拿到"每回合追加"的时间，人一操作就恢复控制。
   - 环境变量沿用 monopoly 的命名方式：`CATAN_TURN_BANK=90s`、`CATAN_TURN_INCREMENT=30s`、`CATAN_BOT_DELAY=800ms`。
   - 结论：**采用时间银行**，但超时的后果仍是"bot 代打本步"，不要照搬 BGA 的跳过或踢人。我们没有账号和 ELO，踢人只会让局面少一个人。

3. **离开即 zombie：永久 bot，等级定为 BGA 的 2 级，交易部分做到 3 级。** 和 BGA 一样，主动离开的座位永久变成 bot，并且**不能结束游戏**，即使只剩 1 个真人也照常打完 [11]。bot 能力参照 BGA 分级：建造和放强盗用 2 级贪心（选眼前收益最大的动作，平局再用注入的随机数决定）；交易回复用 3 级（"只接受对自己有利的交易"[11]），不要一律拒绝，否则真人会发现这个座位"交易死了"。实现上要求**每个玩家可行动的阶段都必须注册 bot 处理函数**，对应 BGA "zombie 在所有非 GAME 状态都是必需的" [12]；CI 里加一条测试：所有阶段都由 bot 代打时，一局能从开局走到结束（相当于 BGA 调试菜单里"自动调用所有活跃玩家的 zombie"的按钮 [11]）。bot 处理函数调用的是和真人**同一套**动作校验，不另写规则分支，对应 BGA "ordinary rule validation should work for both human and zombie actions" [14]。

4. **断线与离开分开处理（重连恢复）。** BGA 用不同图标区分"可能断线"和"已离开" [8]，我们照做：
   - 断线（WS 断开）：头像变灰，显示"连接中断"图标；轮到他时照常倒计时，到时由 bot 代打；重连后恢复控制（monopoly 已有的行为）。每条 `game.state` 都带完整视图，重连自动修复。
   - 主动离开（点"退出对局"并确认）：头像换成 bot 角标，**不可恢复**，再进房间只能观战。
   - 可选的轻量惩罚：本机记一个"中途离开次数"，房间列表的座位上显示，参照 BGA karma 的"可见即威慑" [10]。不做封禁，不上传服务端。

5. **掷出 7 的同时弃牌 = 多人同时行动阶段（MULTIPLE_ACTIVE_PLAYER）。** 进入 `Discard` 阶段时，服务端把所有手牌 ≥8 的座位设为激活，同时下发 `mustDiscard[seat] = floor(n/2)`。每人提交后只把自己设为非激活，最后一人提交后自动进入 `MoveRobber`，对应 `setPlayerNonMultiactive` 的行为 [13]。具体参数：
   - 弃牌窗口 **20 s**（快档 15 s），独立计时，不扣时间银行。超时由 bot 弃牌，策略是"保留最接近完成建造的组合"。
   - 已提交的人看到"等待 X、Y 弃牌"和剩余秒数。BGA 社区有人请求允许提前锁定弃牌 [20]，说明等待本身让人难受，所以窗口要短，进度要看得见。
   - 不需要弃牌的人（包括掷骰者）看到同样的进度条；没有人需要弃牌时，这一阶段直接跳过、不下发，参照 BGA 的 `_no_notify` [12]。

6. **强盗交互（MoveRobber → Steal）。** `MoveRobber` 是单人行动阶段：可放的地块高亮，当前所在地块置灰（规则要求必须移走 [22]）；点地块后弹出确认气泡，显示"将阻挡：8 点 / 影响 2 名玩家"。`Steal` 阶段：没有可偷的人时直接跳过；只有 1 名受害者时服务端自动执行（相当于 GAME 状态）；有 2 名以上时由行动者选人，候选卡片显示每人手牌数，规则本来就允许问手牌数 [22]。被偷的那张牌由服务端注入的下标决定，偷牌者和受害者看到的是具体资源，其他人只看到"偷走 1 张"（私有数据按座位过滤，对应 BGA 的 `_private` [12]）。选人窗口 15 s，超时由 bot 选（优先选分数最高的人）。可以做一个"友好强盗"房间开关（BGA 的 Friendly Robber：不能放在只有 2 分的玩家旁边 [5]），但它属于规则变更，要走规则文档评审。

7. **交易 UI 协议（Propose → Respond → Confirm）。** 拆成三个阶段：
   - `TradeCompose`（ACTIVE_PLAYER，属于主回合，扣时间银行）：当前玩家编辑"给出 / 想要"，发起后广播给所有其他座位。
   - `TradeRespond`（MULTIPLE_ACTIVE_PLAYER，只激活其他座位）：每人选**接受 / 拒绝 / 还价**（还价 = 提交一个修改后的报价，只对发起人可见、可选）。窗口 **15 s**，超时视为拒绝（我们现有的规则）；bot 只回复，从不主动发起。
   - `TradeConfirm`（ACTIVE_PLAYER）：发起人看到各座位的回复卡，可以点某一张"接受"或"还价"来成交，也可以取消。参照 BGA 的"等所有回复 / 第一个回复就提醒"选项 [4][19]：默认**所有回复到齐或窗口到时**才进入确认；有人接受时发起人这边立即震动提示，并可以提前确认，提前确认后其余回复作废。
   - 防拖延：每回合最多发起 **3 次**报价（BGA 社区的拖延问题 [18]），超过后 Trade 按钮置灰并显示"本回合交易次数已用完"。另外给每个玩家一个"本局自动拒绝所有交易"开关（BGA 的 auto-reject [18]），bot 不受影响。
   - 成交前服务端重新校验双方手牌（防止期间状态变化），不信任客户端提交的数量。

8. **隐藏 VP 的显示。** 学 BGA 的玩家面板（图 1）：对所有人只显示**公开分**（建筑 + 最长道路 + 最大军队）、手牌数、未打出的发展卡数、已打出的骑士数。VP 卡只在本人面板上以"+1 隐藏分"的小角标显示（其他人只能看到"发展卡 ×N"）。在自己回合内，总分（含 VP 卡）达到 10 分时，引擎立即判定胜利；结算时翻开所有 VP 卡，做 600 ms 翻牌动画，与 BGA 帮助页"达到足够分数才翻开"的描述一致 [5]。

9. **新手引导。** 首页放"学习 / 开始"两个并列大按钮（BGA 的 Learn or Play，图 2 [4]）。"学习"进入一个和 bot 对打的固定剧本：用我们自己设计的固定地图（不照搬官方新手地图的布局，见 research/README.md 的 IP 备注），固定骰序，覆盖掷骰、建路、交易、7 和强盗。房间有"轻松开局"开关，参照 BGA 的 Easy Start（前 2 个回合掷出的 7 重掷 [5]）。这同样是规则变更：重掷的骰子也由服务端注入，开关写进对局参数并接受确定性测试。右侧常驻建造费用卡和 4:1 兑换提示（图 1 右下角的 BUILDING COSTS + Rates）。

10. **引擎阶段状态机按 BGA 的四种类型建模。** 在 Go 引擎里给每个阶段标一个类型，房间层据此决定计时和 bot 接管方式：

    | 阶段 | 类型 | 谁可以行动 | 计时 | 超时/离开时的 bot |
    |---|---|---|---|---|
    | SetupSettlement / SetupRoad | ACTIVE | 当前座位 | 时间银行 | 贪心选点 |
    | Roll | ACTIVE | 当前座位（可先打骑士） | 时间银行 | 直接掷骰 |
    | Produce / NextPlayer / CheckWin | GAME | 无 | — | — |
    | Discard | MULTI | 手牌 ≥8 的座位 | 20 s 独立窗口 | 贪心弃牌 |
    | MoveRobber | ACTIVE | 当前座位 | 时间银行 | 挡分数最高者 |
    | Steal | ACTIVE（单受害者时为 GAME） | 当前座位 | 15 s | 选分数最高者 |
    | Main（交易/建造/打牌） | ACTIVE | 当前座位 | 时间银行 | 贪心建造后结束 |
    | TradeRespond | MULTI | 除发起人外 | 15 s | 有利才接受 |
    | TradeConfirm | ACTIVE | 发起人 | 时间银行 | 选对自己最有利的接受者或取消 |

    约束：①每个 ACTIVE/MULTI 阶段都必须有 bot 处理函数，单测枚举所有阶段检查 [12]；②bot 处理函数不能结束游戏 [11][15]；③每个阶段带 `prompt`（别人看到的）和 `promptMine`（自己看到的）两条文案，对应 `description` / `descriptionMyTurn` [12]；④视图按座位过滤，手牌和 VP 卡只发给本人 [12]；⑤阶段 ID 一旦上线就不再改，避免进行中的对局恢复出错（BGA 对 state ID 有同样的警告 [12]）。

11. **随机地图的"6/8 不相邻"有官方依据，补上港口配置。** Catan 官方规则 Almanac 的 "Set-Up, Variable" 一节写明：完全随机布数字时 "the tokens with the red numbers must not be next to each other"，必要时交换 [22]。这正是我们的"平衡地图"规则，可以直接引用。港口一共 9 个，随机放在边框的港口位上 [22]；规则又写 "There is only 1 special harbor for each type of resource" [22]，所以是 5 个 2:1 专用港 + 4 个 3:1 通用港（数量由前两条推出；图 1 里能数到 4 个 "3:1" 和 5 个 "2:1"，与之吻合）。A–R 字母和数字的对照见第 4 节（已按官方插图核实）。

## 4. 证据素材

本篇没有代码片段，下面都是一手资料原文。

### BGA 平台计时与惩罚（en.doc.boardgamearena.com / BGA 新闻）

- "On Board Game Arena you are playing "live" (real time) or "turn-based" (asynchronously). In both cases, you have an allotted delay to play your moves." [6]
- "Note: your allotted time to think cannot get higher that your initial time to think." [6]
- "As soon as you run out of time (negative clock), you get a clock penalty." [6]
- "When a player has a negative clock, any one of their opponents can make them skip their turn. Once this has been done, all following turns are skipped automatically." [6]
- "In addition, Player A will get a "leave" penalty on their profile and an additional -10 ELO points penalty." [6]
- "Expelling an opponent is always a volunteer action, so you can agree with your opponent to forget the time limit if you want to." [6]
- "If your opponent does not play and run out of time, this is always more interesting for you to try to make them rejoin the game than to punish them with penalties or skipping turn." [6]
- "the game clock has an initial time (which is also a maximum time) and an additional time per move values." / "Ex: 3mn + 45s / turn." [7]
- "the introduction of this algorithm decreased the allotted time for "fast" and "normal" speeds" [7]
- 注：Game clock 页顶部标注 "This content is deprecated"，并指向 boardgamearena.com/#!faq [6]。当前 FAQ 由 JS 渲染，本次没有打开核对，各速度档的具体秒数待核实。
- "giveExtraTime($playerId, $specificTime = null)… Add thinking time for a player in a real-time game. It has no effect in turn-based play." [14]
- "Remaining time is capped at the table's maximum. … Additional time for beginners is doubled without doubling the cap." [14]

### FAQ 与信誉

- "this player must make a move now, but is probably not aware of this fact. If the situation doesn't change, it might suggest that this player has a connection issue." [8]
- "this player is a "zombie" (has left the game or been fired from the game). The game is going on without this player." [8]
- "If the player is not coming back, you can skip their turn as soon as the clock is negative. This player will get a "leave" penalty and you will win "by forfeit"." [8]
- "New players starts at 75☯, each game played to the end gives you +1☯" / "each time you leave a game in progress you lose 10☯ (or 20☯ if you are a recidivist)." [10]
- "Board Game Arena has a very efficient system to discourage players to leave the games (more than 98% of the games comes to a normal end)." [9]
- "Each table has an administrator, who is the table creator. It is the responsibility of the table administrator to start the game when he or she is satisfied with the number of players who have joined the table." [8]

### Zombie 模式（BGA Studio 文档）

- "When a player leaves a game, either by quitting or by being expelled after running out of time, they become a "zombie player". The game's results no longer count toward statistics, but the remaining players must still be able to finish the game." [11]
- "Zombie mode lets the remaining players finish the game with a bot that replaces the player who left." [11]
- "For example, in Catan, roll the dice and pass." （Level 0）[11]
- "For example, in Catan, roll the dice and take a random legal action." （Level 1）[11]
- "For example, in Catan, roll the dice and take the action that gives the zombie player the most points." （Level 2）[11]
- "For example, in Catan, accept trades only when they benefit the zombie player, instead of declining all trades." （Level 3）[11]
- "Ideally, aim for level 1 or 2 in your implementation." [11]
- "Do not try to end the game early, even in a two-player game. The zombie is there to allow the game to continue, not to end it." [11]
- "Leaving a game in Friendly mode does not incur a karma penalty. In other modes, leaving reduces your karma." [11]
- "The zombie function is mandatory in all states except GAME states." [12]
- "You are trying to end the game from a zombie method. This is not allowed. The zombie logic must continue the game as best it can." [15]
- "if the zombie turn is called again, framework detects a infinite loop and cancels the game." [15]
- "We now recommend making the zombie player playing randomly, instead of passing as a default." [16]
- "Check whether the current player has left or been expelled. Keep zombie-specific decisions in the zombie callback; ordinary rule validation should work for both human and zombie actions." [14]

### 状态机框架（BGA Studio 文档）

- "StateType::ACTIVE_PLAYER: One player is active and must play" / "StateType::MULTIPLE_ACTIVE_PLAYER: Multiple players can be active and must play" / "StateType::GAME: No player is active. This is a transitional state that performs automatic operations specified by the game rules" [12]
- "In a MULTIPLE_ACTIVE_PLAYER state: You can, and must, set the active players during the state. Players can be activated or deactivated at any time during the state." [12]
- "This structure requires one multiactive state for the first phase, a pair of states ( ACTIVE_PLAYER and GAME ) for the second phase, another pair for the third phase, and a final GAME state for round upkeep." [12]
- "By default, all data returned by this method is public to all players . Do not include private data in the public arguments" [12]
- "Once your game is in production, changing a state ID will cause games in progress, including turn-based games, to behave unpredictably." [12]
- "gamestate->setPlayerNonMultiactive($playerId, $nextState) Deactivate one player. If none remain active, trigger $nextState." [13]
- "bga_rand($min, $max): int … Use this framework function for dice rolls and other individual random choices." [13]
- "When giving their turn to a player, you give them some extra time with the giveExtraTime() function" [24]

### BGA Catan 规则帮助页

- "If you roll a 7, no one gets any resources and players with 8 resources or more must discard half of them (rounded down). You must move the robber to a new terrain and steal 1 random resource from a player who has a settlement or city next to that terrain." [5]
- "Victory Point cards: some development cards are worth 1 victory point. They are kept hidden until you have sufficent points to win." [5]
- "If a player has 10 or more victory points during their turn (including victory points cards), they reveal them and the game ends with their victory." [5]
- "Easy Start: Players reroll any 7s they obtain in their first 2 turns." [5]
- "Friendly Robber (Base Game only): The robber may not move to a terrain that is adjacent to a settlement of a player with only 2 victory points." [5]
- 社区攻略页提到数字版的"假交易"把戏："saying you want to trade a gold for a sheep but when you make the offer put in ore instead" [23]。所以确认界面要把"给出 / 得到"的资源图标放大显示。

### 交易相关的社区讨论

- "you can stall the game indefinitely by making new trade proposals." / "You can also force your opponents to waste time off their clock answering your trade proposal." （FSKFSK，2026-07-05，nik592 帖中引用）[18]
- "there is already a setting to auto--reject trades" （mrdoctor，2026-07-05）[18]
- "No, because then the players evaluating trades can make the active player unfairly lose time." （tbhp，2026-07-05，回应"交易思考时间该扣发起人"）[18]
- 功能请求 #97633 标题："Trade notification/alert when someone _accepts_ or counteroffers" [19]。**搜索摘录**（没能打开原页核对，待核实）："Currently you have two options for when to return to your turn after proposing a trade: Either when the first person responds, or when all other players respond." [19]
- 功能请求 #115338 标题："allow players to lock in their split before others have discarded" [20]。搜索引擎对内容的转述是"有人超过手牌上限时，所有操作暂停，直到这些人都弃完"（非原文，待核实）[20]。
- 其他相关请求标题："TRADE suggestions summary & solution purposal (mock-up included)"、"Trade interface to accept or reject does not appear"、"Add table option to allow/disallow turning trades off." [21]

### 官方规则（CATAN 25 周年版规则 + Almanac）

- "Place the number tokens on the terrain hexes in alphabetical order, proceeding counterclockwise toward the center. Skip the desert." [22]
- "Important: Alternatively, you can use a fully random set-up. … In such case, the tokens with the red numbers must not be next to each other. You may have to swap tokens to ensure that no red numbers are on adjacent hexes." [22]
- "Now take the 9 harbor pieces (the small 5-sided pieces with ships on them) and randomly place one on top of each harbor on the frame." [22]
- "Special Harbor (2:1): There is only 1 special harbor for each type of resource" / "Generic Harbor (3:1): Here you may exchange 3 identical resource cards for any 1 other resource card during your trade phase." [22]
- "Important: The 4:1 trade is always possible, even if you do not have a settlement on a harbor." [22]
- "If there are 2 or more such players, you may choose your victim." / "(However, you can always ask players about the number of cards they hold. They must answer truthfully.)" [22]
- **A–R 字母与数字对照：** 规则 PDF 的文字只说按字母顺序、从一角开始逆时针螺旋往中心放，具体对照只印在 Almanac 第 17 页的 Illustration Q 插图里，文本提取拿不到。已对照插图沿箭头逐个读出（见 [catan-rules-study.md](catan-rules-study.md) §2.2）：A5 B2 C6 D3 E8 F10 G9 H12 I11 J4 K8 L10 M9 N4 O5 P6 Q3 R11 [22]。

### 授权与上线

- "The Board Game Arena team would like to thank the CATAN team, as well as Klaus Teuber, the game designer, for their authorization and help during the adaptation of the game to our platform." [2]
- "CATAN is now accessible to the more than 8 million Board Game Arena players around the world as a premium game." [3]
- "Like all games on BGA, CATAN can be played in real time, or paused and picked up later." [4]

## 5. 截图与参考图

本篇不下载图片，只描述并给出链接。

- **图 1：BGA Catan 对局界面（英文）。** https://www.catan.com/sites/default/files/2022-07/CATAN_BGA_Screen_EN_1_sm.jpg （页面 https://www.catan.com/catan-board-game-arena ）[4]
  顶部状态栏 "Trade & Build phase: You must play or pass"，右边是蓝色 Trade 和红色 Pass 按钮。中间是 19 块六边形地图，沙漠上放着强盗，红色数字是 6 和 8，数字下有概率点。海上有 9 个港口：4 个 "?/3:1"，5 个 "2:1" 并带资源图标。左侧依次是玩家旗帜和剩余发展卡数（25）、红色 Trade 按钮、"Your hand"（各资源图标和数量）。右侧是每个玩家的面板：公开分（"2★"）、手牌数、发展卡数、骑士、最长道路，以及剩余的路 / 定居点 / 城市库存（13/3/4）；当前玩家面板里有 "Configure trade alerts" 设置条。再往下是滚动日志（"test2 rolls dice"、"B gets …"）和桌内聊天。右下角是 BUILDING COSTS 卡，含 4:1 兑换比例。地图右侧竖排三个大号库存图标（路 13、定居点 3、城市 4）。
- **图 2：BGA Catan 游戏页。** https://www.catan.com/sites/default/files/2022-07/CATAN_BGA_Screen_EN_2_sm.jpg [4]
  标签有 Popular / Premium / Award-winning games，信息栏 "3 - 4"、"53 mn"、"Complexity: 2 / 5"。中间并排两个大按钮 "Learn" 和 "Play"。右边是正在进行的对局缩略图（"Watch a game in progress (4680 games)"），下方是图片区、规则 PDF（"Base Rules 2020"）和 "How to Play" 视频。
- **图 3：BGA 游戏页盒图。** https://x.boardgamearena.net/data/gamemedia/catan/box/en_280.png?h=1751536970 [1]
- **BGA 上线公告内嵌视频：** https://www.youtube.com/embed/WhG1KMo1600 [2]（内容没有看，待核实）
- **官方规则插图：** Illustration O/P/Q（地形、港口、数字片的摆放）在 [22] 的第 16–17 页，A–R 对照已按 Illustration Q（第 17 页）核实。

## 6. 参考资料

1. https://en.boardgamearena.com/gamepanel?game=catan （BGA Catan 游戏页，2026-12-17 抓取）
2. https://en.boardgamearena.com/news?id=606 （BGA 公告：Catan 上线，2022-06-22）
3. https://www.catan.com/catan-fans/news/catan-now-available-board-game-arena （Catan 官网新闻，2022-06-22）
4. https://www.catan.com/catan-board-game-arena （Catan 官网 BGA 专页，含两张界面截图）
5. https://en.doc.boardgamearena.com/Gamehelpcatan （BGA Catan 规则帮助页）
6. https://en.doc.boardgamearena.com/Game_clock （BGA 计时说明，页面已标注 deprecated）
7. https://en.boardgamearena.com/news?id=405 （BGA 新闻：Fast turn based and other clock improvements）
8. https://en.doc.boardgamearena.com/Faq （BGA FAQ 旧版 wiki）
9. https://en.doc.boardgamearena.com/Turn_based_FAQ
10. https://en.boardgamearena.com/news?id=304 （BGA 新闻：Introducing: new reputation system and Karma）
11. https://doc.studio.boardgamearena.com/framework-documentation/back-end/zombie-mode/ （BGA Studio：Zombie Mode）
12. https://doc.studio.boardgamearena.com/framework-documentation/back-end/game-state-classes/ （BGA Studio：Game state classes）
13. https://doc.studio.boardgamearena.com/framework-documentation/back-end/main-game-logic/ （BGA Studio：Main game logic，含 setPlayerNonMultiactive、bga_rand）
14. https://doc.studio.boardgamearena.com/framework-documentation/back-end/main-game-logic/players/ （BGA Studio：Players，含 giveExtraTime、isCurrentPlayerZombie）
15. https://en.doc.boardgamearena.com/Troubleshooting （Zombie mode 报错一节）
16. https://en.doc.boardgamearena.com/BGA_Studio_Migration_Guide （"Updated Zombie Mode documentation and recommendations"）
17. https://en.doc.boardgamearena.com/Your_game_state_machine:_states.inc.php （旧版 states.inc.php 文档，状态类型的旧写法）
18. https://forum.boardgamearena.com/viewtopic.php?p=258912 （BGA 论坛：交易拖延、自动拒绝、时钟归属讨论，2026-07）
19. https://boardgamearena.com/bug?id=97633 （功能请求：交易接受/还价提醒；原页 JS 渲染，内容来自搜索摘录）
20. https://en.boardgamearena.com/bug?id=115338 （功能请求：弃牌提前锁定；内容来自搜索摘录）
21. https://boardgamearena.com/bug?id=63323 、https://gl.boardgamearena.com/bug?id=61415 、https://boardgamearena.com/bug?id=74393 （交易相关请求，仅引用标题）
22. https://cdn.shopify.com/s/files/1/0024/8617/3749/files/catan-25th-rules_eng-200313.pdf （CATAN 官方规则 + Almanac，25 周年版，含 "Set-Up, Variable"、"Harbors"、"Knight Cards" 条目）
23. https://en.doc.boardgamearena.com/Tips_catan （BGA 社区 Catan 攻略页）
24. https://en.doc.boardgamearena.com/Pre-release_checklist （BGA Studio 上线前检查清单）
