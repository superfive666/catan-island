# 03 · Catanatron 调研报告

> 调研日期：2026-12-17。研究对象是开源 Python 卡坦引擎 Catanatron。源码在 commit `ecf931181b9a65bb4116a2153fb78c16f1438e00`（2026-09-08，版本 3.3.0）上**只读不运行**，文中行号都对应这个 commit。仓库许可证是 **GPL-3.0**，所以本项目只借鉴设计思路，**不复制任何代码**到我们的 Go 引擎。文中的胜率和性能数字都出自作者自己的文档或开发日志，本次没有复现。

## 1. 游戏与团队简介

Catanatron 是 Bryan Collazo（GitHub `bcollazo`）的个人开源项目，2020-08-15 建仓。截至调研日 GitHub 上约 453 star、160 fork，最近一次 push 在 2026-09-16 [1][7]。仓库描述是 "Settlers of Catan Bot Simulator and Strong AI Player"，README 写的目标是 "find the strongest Settlers of Catan bot possible" [1]。

仓库由四部分组成：

- **核心引擎** `catanatron/catanatron`：状态、走法生成、动作结算、序列化。
- **内置 bot**：Random、WeightedRandom、VictoryPoint、ValueFunction、GreedyPlayouts、MCTS、AlphaBeta、SameTurnAlphaBeta，共 8 个。在 `players/__init__.py` 第 32–42 行注册为 CLI 短名 R/W/VP/F/G/M/AB/SAB，加上人类玩家 H。
- **Gymnasium 强化学习环境**，以及 `catanatron_experimental` 里的 DQN、SPSA 调参等实验。
- **Web UI**：React + Vite 前端加 Flask API，用 Docker 起，可以看 bot 对局或亲自对战 [1]。

作者 2021 年在 Medium 发过一篇长文《5 Ways NOT to Build a Catan AI》[3]（仓库里也有一份 `docs/BLOG_POST.md`），记录了从随机 bot、价值函数、监督学习、MCTS 到 RL 的一路试错。目前排行榜第一是 **AlphaBeta（深度 2）加手写价值函数** [4]。

它和本项目的关系：Catanatron 的核心同样是"状态 + 合法动作列表 + 动作结算"，几乎就是一个 Python 版的 `Apply(State, Action)`。它在坐标系、走法生成、随机注入和 bot 评估这几块有现成答案可以参考；多人交易谈判、超时、同时弃牌这几块它没有做，或者做得很简化。

## 2. 它最出色的是什么、为什么好

**一、坐标系：瓦片用立方坐标，顶点和边用整数 id，邻接关系在建图时一次算好。** 瓦片用 cube 坐标 `(x, y, z)`，三者之和为 0（`coordinate_system.py` 第 6–29 行）。地图模板按"中心、第一圈、第二圈、外圈水域"列出 37 个坐标（`map.py` 第 137–179 行）。建图时逐块放瓦片，`get_nodes_and_edges` 先**复用相邻瓦片已经分配的顶点和边**，剩下的才自增分配新 id（`map.py` 第 403–471 行）。最终得到 54 个顶点和 72 条边（`map.py` 第 21–22 行）。边用排好序的顶点对 `(n1, n2)` 表示。港口本身也是外圈的一块"瓦片"，带一个朝向，朝向决定哪两个顶点享受港口（`map.py` 第 486–494 行）。强盗只是 `Board.robber_coordinate` 一个坐标，开局放在沙漠（`board.py` 第 77–81 行）。这套设计的好处是：瓦片几何用坐标运算，规则判断全部变成整数图上的查表，引擎热路径里不出现浮点和几何计算。

**二、走法生成是一个按提示类型分派的纯函数。** `generate_playable_actions(state)` 读 `state.current_prompt`，可能的值有 BUILD_INITIAL_SETTLEMENT、BUILD_INITIAL_ROAD、PLAY_TURN、DISCARD、MOVE_ROBBER、DECIDE_TRADE、DECIDE_ACCEPTEES 七种，按值分派到各个 `*_possibilities`，返回**完整展开**的 Action 列表（`actions.py` 第 46–117 行）。例如移动强盗会展开成"每个地块 × 每个可偷的对手"。`Game.execute` 用"动作是否在列表里"做校验（`game.py` 第 23–34 行），bot 也只从这个列表里挑。规则正确性因此集中在一个地方，bot、UI 和 RL 环境共用同一份合法动作。作者的开发日志记录过分支因子的分布：均值约 4.6，中位数 1，最大 279 [6]。

**三、随机结果写进动作记录，回放时不需要 RNG。** `Game(seed)` 只创建一个 `random.Random(seed)`（`game.py` 第 99–100 行），地图洗牌、座次、发展卡洗牌、掷骰、偷牌都从这一个流里取。更关键的是 `ActionRecord(action, result)`：掷骰的结果、偷到的牌、抽到的发展卡都记在 `result` 里（`enums.py` 第 126–138 行）。`apply_roll`、`apply_move_robber`、`apply_buy_development_card` 在拿到 `action_record` 时**直接使用其中的结果，不再访问 RNG**（`apply_action.py` 第 236–265、268–313、354–370 行）。测试 `tests/test_replay.py` 回放前把 `game.state.random = None`，注释写着 "any draw from the stream is a bug"，证明仅凭日志就能重建整局 [1]。这和我们"服务端注入骰子、偷牌下标"的做法本质相同，只是 Catanatron 由引擎自己掷骰，然后把结果回填到记录里。

**四、价值函数 bot 实现便宜，效果在它的 bot 里排得很前。** `ValueFunctionPlayer` 做的是一层贪心：对每个合法动作复制一份游戏、执行、打分，取最高分（`value.py` 第 166–186 行）。打分是十几个特征的线性加权（`value.py` 第 22–39、59–121 行），权重按量级分层：公开分 3e14 远大于产出 1e8，产出远大于"修一条路后可达的产出" 1e4，再往后是可建点 1e3、手牌协同 1e2，最后才是道路长度、骑士数这些小项。量级分层相当于一个**字典序优先级**：先保证拿分，其次扩产出，最后才看手牌。作者在 3 人局里测过 ValueFunction 对 Random + WeightedRandom 赢了 991/1000 局 [5]，排行榜上它 1v1 对 GreedyPlayouts(25) 胜 90%，只输给在它之上再搜两层的 AlphaBeta(2)（80%，样本仅 25 局）[4]。

**五、性能方向：状态做成扁平字典，复制很便宜。** 每个玩家的状态是 `P0_WOOD_IN_HAND` 这类扁平键值（`state.py` 第 20–43 行），资源用长度 5 的频数数组（`decks.py` 第 1–5 行的说明）。作者写道，改成函数式风格以后 "copying a game is a matter of copying a Python dictionary of primitives"，单局耗时降到毫秒级；剩下的时间大约一半在走法生成、一半在状态修改 [5]。开发日志里的一组历史数字：1000 局 4 人随机对局，平均每局 959 次决策、275 回合、0.188 秒 [6]。官网的说法是 "thousands of Catan games per minute" [2]。

**六、隐藏信息投影做得干净。** `serialization.client_view(doc, perspective)` 会删掉随机种子和发展卡牌堆的顺序，只保留各类牌还剩几张；按视角把其他人的手牌压成总数，并删掉其他人的 `ACTUAL_VICTORY_POINTS`，这个值里含藏着的胜利点卡；同时抹掉日志里别人的私密结果（`serialization.py` 第 353–406 行）。注释写的是："a bot on the wire sees exactly what a person across the table would"。

**它的简化和缺口**（下面"推断"指只读代码得出的结论，没有运行验证）：

- **7 点弃牌是逐人逐张进行的。** `apply_roll` 算出各人要弃几张，然后按座位顺序把行动权交给第一个要弃牌的人，每次 DISCARD_RESOURCE 只弃 1 张，弃完再交给下一个人（`apply_action.py` 第 278–299、316–351 行），**不是同时弃牌**。
- **玩家交易只有"顺序问一圈"。** 支持 OFFER/ACCEPT/REJECT/CONFIRM/CANCEL 五种动作，但没有还价。OFFER_TRADE 从不出现在 `generate_playable_actions` 里，只能由人类在 `is_valid_action` 的特判中发起（`game.py` 第 23–49 行），所以**内置 bot 从不发起交易**，RL 动作空间里也只有海上交易（`gym/envs/action_space.py` 第 49–69 行）。推断：`is_valid_trade` 只检查报价非空、两边资源不重叠，**不检查发起方是否真的有这些牌**；`apply_confirm_trade` 直接加减，没有断言（`apply_action.py` 第 512–525 行）。
- **银行资源不足时谁都不发。** 某种资源总需求超过银行库存，就整类不发（`apply_action.py` 第 581–597 行），没有官方"只有一人受影响时把剩余的给他"的例外（官方规则细节**待核实**）。
- **最长路被截断后重新归属的写法比较粗。** 用 `max(road_lengths)` 重新指定持有人，没有"至少 5 条"的门槛，也没有平局规则（`board.py` 第 136–145 行）。推断：在道路端点建对手村庄时，该顶点会从连通分量里删掉（第 146–150 行），通向这个村庄的那条边可能不再计入长度。和官方规则是否一致**待核实**。
- **胜利检查不限于自己的回合。** `winning_color` 每一步都检查所有玩家（`game.py` 第 192–207 行）。另有 `TURNS_LIMIT = 1000` 防止随机 bot 死循环（`game.py` 第 20 行）。
- **bot 和引擎共用一个 RNG 流。** RandomPlayer、epsilon 探索、MCTS 的 select 都从 `game.state.random` 取数；`State.copy()` 刻意共享同一个流（`state.py` 第 166–167 行）。结果是 bot 的实现细节会改变之后的骰子序列。对"纯确定性 bot"来说，这是反面教材。

## 3. 对本项目的具体借鉴建议

> 原则：引擎是纯函数 `Apply(State, Action) -> (State, []Event, error)`，内部没有 RNG；bot 是纯函数 `bot.Decide(view, seat) Action`。以下建议都遵守 monopoly 项目 GAME-RULES §13 的确定性约定。Catanatron 是 GPL-3.0，只借思路，不抄代码。

1. **坐标与拓扑：瓦片用 cube 坐标，顶点 0–53、边 0–71 用整数 id，邻接表作为静态常量。**
   - 写一个**离线生成器**，从 19 块陆地加 18 块外圈水域的 cube 坐标出发，照 Catanatron"先复用邻居、再自增"的思路生成下列表，产出 `topology_gen.go` 提交进仓库：`TileVertices[19][6]`、`TileEdges[19][6]`、`VertexTiles[54][]`（1–3 个）、`VertexNeighbors[54][]`（2–3 个）、`VertexEdges[54][]`、`EdgeVertices[72][2]`、`PortSlots[9]{V1, V2}`。
   - 运行时只查表。表要有单元测试：54/72/19 这几个计数、每个顶点度数 2–3、每条边恰好 2 个端点、`VertexTiles` 和 `TileVertices` 互为反向索引。
   - 边用**整数 id**，不要像 Catanatron 那样用 `(n1, n2)` 元组。它不得不在 `roads` 里同时存正向和反向两份（`board.py` 第 198–199 行）。
   - **引擎里任何地方都不要遍历 Go map**，Go 的 map 遍历顺序是随机的。Catanatron 依赖 Python dict 的插入顺序，这一点迁移到 Go 很容易踩坑。一律用数组或排序后的切片。
2. **港口和强盗的建模。**
   - 港口位置固定，9 个槽位，**类型由服务端洗牌注入**。基础图的组成照搬 Catanatron 和官方：**5 个 2:1 单资源港（木、砖、羊、麦、矿各一）+ 4 个 3:1 通用港**（`map.py` 第 96–108 行）。
   - 状态里存 `PortType[9]`，再派生 `VertexPort[54]`。
   - 强盗只存一个 `RobberTile int`，开局等于沙漠下标。
   - MOVE_ROBBER 的合法目标是"除当前位置外的所有陆地 × 当前可偷的对手（手里至少 1 张牌），或者不偷"。这和 Catanatron 的展开方式一致（`actions.py` 第 222–249 行）。
3. **合法动作生成：`LegalActions(state, seat) []Action` 是引擎的一等公民，`Apply` 的校验就是"动作在不在这个列表里"。**
   - 分派依据用 Phase 枚举：Setup1Settlement、Setup1Road、Setup2Settlement、Setup2Road、PreRoll、Main、RoadBuilding、Discard、MoveRobber、TradePending。
   - 合法性规则只写一份。bot、超时托管和 UI 的按钮高亮（"可建点"小圆点）都从这一个函数取。
   - 参数多的动作不要全部展开（Catanatron 的 OFFER_TRADE 也没有展开）。玩家间交易的报价和"同时弃牌"的弃牌组合用**结构校验函数**，例如 `ValidateOffer`、`ValidateDiscard`，不进列表。
   - Catanatron 的漏洞要补上：**报价必须校验发起方手里确实有这些牌**，确认成交时还要再校验一次双方手牌。（R22/R25：资源变更以服务端状态为准。）
4. **随机注入：所有随机性都在 `NewGame` 参数和 Action 字段里，引擎里没有 RNG。**
   - `NewGame(config, seatOrder, tileOrder, numberLayout, portOrder, devDeckOrder) → State`。发展卡牌堆像 monopoly 的 chanceOrder 一样在开局固定顺序，买卡时弹出栈顶。
   - `Roll{D1, D2}` 由服务端用 `crypto/rand` 填入骰子点数（R12：禁用 `math/rand`）。
   - 移动强盗分两步：玩家提交 `MoveRobber{Tile, Victim}`，服务端补一个 `StealIndex`，取值 0 到"被偷者手牌数 − 1"，引擎把它映射成具体的牌，映射前对手牌做规范排序。
   - 这样日志本身就是 Catanatron 的 `ActionRecord.result`，回放时不需要任何随机源。测试照 `test_replay.py` 写：同一份开局参数加同一份日志，必须逐字节复现状态 JSON。
5. **平衡棋盘（6 和 8 不相邻）：由服务端生成，引擎校验。**
   - Catanatron 默认用 `official_spiral`：从固定角 `(2,-2,0)` 出发，按官方 A–R 顺序螺旋放数字，跳过沙漠（`map.py` 第 380–399 行），**没有显式的 6/8 检查**。可选的 `random` 模式则完全不做约束。
   - 我用独立脚本重写了它的螺旋算法（没有导入它的代码），19 种沙漠位置下 **6/8 相邻都是 0 次**。也就是说，官方螺旋序列本身就保证红色数字不相邻。这个结论依赖于我对其算法的复刻，**待核实**。
   - 我们的方案：服务端用 `crypto/rand` 洗瓦片和数字，用"拒绝采样直到 6/8 互不相邻"生成布局；也可以直接用螺旋法，再随机选起始角和方向，增加变化。
   - `NewGame` 里必须**再校验一次**，相邻就返回 error。引擎不负责生成，只负责校验。
   - 另写一个属性测试：一万个种子下生成器从不产出相邻的 6/8。
6. **7 点同时弃牌：一次提交全部，不像 Catanatron 那样逐张进行。**
   - 状态里存 `DiscardPending [4]int`。
   - 任何 `DiscardPending > 0` 的座位都可以发 `Discard{Cards [5]int}`，要求总数正好等于应弃张数、每类不超过手牌。
   - 全部清零后才进入 MoveRobber。期间当前玩家的其他动作都非法。
   - 人类弃牌超时就由 bot 代弃（见第 9 条）。
7. **bot v1 采用"一层贪心 + 分层权重的价值函数"，即 Catanatron 的 F 型。AlphaBeta 和 MCTS 先不做。**
   - **只对确定性动作做前瞻**：建造、出发展卡（年度丰收、垄断、道路建设）、海上交易、结束回合。对每个合法动作 `Apply` 一份克隆状态再打分。Go 里一次决策通常只有几十个候选，开销可以忽略。
   - **随机动作不做前瞻**：掷骰只有一个选择；买发展卡用固定分值规则判断；移动强盗用"挡住对手产出最多、其次偷公开分最高的人"这条启发式。Catanatron 的 `prune_robber_actions` 也是只保留影响最大的那一格（`tree_search_utils.py` 第 165–207 行）。
   - **特征照抄量级分层，数值自己定**：公开分（≫）、自己的期望产出（按点数概率和点数，外加"资源种类数 × 4 × 1/36"的多样性奖励）、减去对手的期望产出、修一条路后可达的产出、可建点数、手牌离"城市 / 村庄"差几张、手牌超过 7 张的惩罚、道路长度（没有可建点时权重才提高）、骑士数。
   - **开局选点**用同一套特征。实际上就是"点数概率和 + 多样性 + 港口匹配"。
   - **必须避免的坑**：bot 不能读 `State` 全量，只能读 `view`，也就是对它这个座位的 `client_view` 投影；bot 不能消耗任何随机数。平局按动作的规范顺序取第一个，保证 `Decide` 纯且可复现。
   - v1 不做：AlphaBeta（Catanatron 的 AB2 每步约 0.01 秒，但需要概率展开 `expand_spectrum`，比较复杂）[6]、MCTS（作者自己说 Python 版跑 100 次模拟要约 3 秒一回合，而且"不是通往超人水平的路"）[3][5]、RL。
8. **bot 的交易响应启发式（Catanatron 没有，需要自己设计）。** bot 只响应，不发起。对每个报价按顺序判断：
   - 手里没有对方要的牌 → 拒绝（也就是合法性检查）。
   - 发起者的公开分 ≥ 胜利分 − 2（10 分制下是 8 分）→ 一律拒绝，不资助领先者。
   - 这笔交易会让发起者**立刻凑齐**城市或村庄，而发起者公开分 ≥ 自己 → 拒绝。
   - 用价值函数算 `Δ = V(交易后) − V(交易前)`，只看手牌协同、超 7 张惩罚、离建造还差几张这几个手牌相关项。Δ > 0 且给出张数 ≤ 收到张数 + 1 时接受，否则拒绝。
   - 还价：v1 bot 不还价。v1.1 可以加一条确定性还价：要是因为"差一张"被拒，就还一个"对方多给一张自己缺的牌"的版本，每个报价最多还一次。
   - 发起者从多个接受者里选一个：人类自己点。人类超时托管时，按"接受者公开分最低优先、再按座位顺序"确定性选择，同样不资助领先者。
9. **超时和托管（Catanatron 没有，需要自己设计）。**
   - 每个"等待某个座位输入"的状态都要有超时：回合内行动、弃牌、移动强盗、交易应答。
   - 超时后服务端以该座位的身份调用 `bot.Decide(view, seat)`，结果作为普通 Action 交给 `Apply`，写入日志时标记 `auto: true`。
   - **交易报价要有整体截止时间**，比如 20 秒；到时未应答的座位按拒绝处理，进入发起者确认阶段。发起者确认也要有超时，超时就取消报价。
   - 每回合发起报价的次数设上限（比如 3 次，R25 要求各种输入都有上界），防止刷屏和死循环。Catanatron 对重复 OFFER 没有任何限制。
   - bot 行动前的延迟（如 800 ms）只在服务端调度层实现，不进引擎。
10. **最长路算法：每次重新全量计算，在边上做 DFS，不维护 Catanatron 那种增量连通分量。**
    - 对每个玩家，从他每条路的每个端点出发做 DFS。已访问的边用 `[2]uint64` 位集记录（72 条边），**路径可以终止在对手村庄所在的顶点，但不能穿过它**（这一点和官方规则对照**待核实**；Catanatron 在端点被占时的处理看起来不同）。
    - 每人最多 15 条路，全量 DFS 在 Go 里是微秒级。触发重算的时机：建路、建村庄（可能截断别人的路）、道路建设卡。
    - 归属规则写清楚再实现：至少 5 条才能拿；挑战者必须严格大于持有者，持有者打平时保留；被截断后若出现平局或无人 ≥ 5，按 GAME-RULES 里明确的条款处理。Catanatron 在这里用 `max()` 取第一个（`board.py` 第 143–145 行），不能照搬。
11. **最大骑士和隐藏分卡。**
    - 最大骑士：已打出骑士 ≥ 3，挑战者严格多于持有者才换人（Catanatron `state_functions.py` 第 46–69 行的逻辑可以直接参考）。
    - 分卡：买到时只加进私有的"实际分"，公开分不变（`state_functions.py` 第 258–271 行）。`view` 投影只给本人看实际分。
    - 胜利判定在**当前玩家的回合内**、每个 Apply 之后检查 `公开分 + 自己的分卡 ≥ 胜利分`。这一点我们比 Catanatron 写得严格，它的 `winning_color` 会检查所有玩家。
    - 同一回合买到的发展卡不能出，每回合最多出 1 张（分卡除外）。出牌可以在掷骰前。这几条照 Catanatron 的 `OWNED_AT_START` 标记即可（`state_functions.py` 第 231–237、337–353 行）。
12. **测试策略：随机对局模糊测试（fuzzing）作为主力，再加交易专项测试。**
    - **模糊测试**：`for seed in 1..N`，用确定性伪随机流（只在测试里用）选座次、布局，每步从 `LegalActions` 里随机挑一个动作，交易和弃牌用随机的合法结构，直到有人获胜或达到回合上限（照 `TURNS_LIMIT` 设 1000）。
    - 每一步都断言以下不变量：
      - 每种资源满足"银行 + 所有手牌 = 19"。
      - 发展卡满足"牌堆 + 手牌 + 已打出 = 25"。
      - 棋子数守恒：15 路、5 村、4 城。
      - 公开分和实际分重新计算后与存储值一致。
      - 6/8 不相邻。
      - `LegalActions` 非空；它生成的每个动作 `Apply` 都不报错。
      - 对随机变异出的非法动作，`Apply` 必须报错，而且状态不变。
    - **回放测试**：每个种子跑完后，用同一份开局参数加日志回放，状态 JSON 必须逐字节相等。这对应 Catanatron 的 `test_replay.py` 和 `test_seeded_games_are_isolated_from_each_other`（`tests/test_game.py` 第 658–683 行）。
    - **bot 对局回归**：在 CI 里跑 1000 局"bot ×4"，统计平均回合数、平局率和超时率，再跑"新 bot 对旧 bot"的胜率，防止改动导致退化。

## 4. 证据素材

仓库 https://github.com/bcollazo/catanatron ，commit `ecf931181b9a65bb4116a2153fb78c16f1438e00`。下面的路径都相对仓库根目录。

### 4.1 基础地图的港口组成和位置

`catanatron/catanatron/models/map.py` 第 93–108 行：

```python
"""Standard 4-player map"""
BASE_MAP_TEMPLATE = MapTemplate(
    [2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12],
    [
        # These are 2:1 ports
        WOOD,
        BRICK,
        SHEEP,
        WHEAT,
        ORE,
        # These represet 3:1 ports
        None,
        None,
        None,
        None,
    ],
```

同文件第 160–163 行（外圈水域，港口是带朝向的"瓦片"，共 9 个槽位，节选）：

```python
        # third (water) layer
        (3, -3, 0): (Port, Direction.WEST),
        (2, -3, 1): Water,
        (1, -3, 2): (Port, Direction.NORTHWEST),
```

说明：基础图是 **5 个 2:1 单资源港 + 4 个 3:1 通用港**，`None` 表示 3:1。港口位置固定在第 161–177 行的 9 个坐标，类型在 `initialize_tiles` 第 337–339 行用 `rng.sample` 打乱。土地是 4 木、3 砖、4 羊、4 麦、3 矿、1 沙漠（第 109–135 行）。

### 4.2 顶点和边在相邻瓦片之间共享

同文件第 422–436 行（节选）：

```python
    # Find pre-existing ones
    neighbor_tiles = [(add(coordinate, UNIT_VECTORS[d]), d) for d in Direction]
    for coord, neighbor_direction in neighbor_tiles:
        if coord not in tiles:
            continue

        neighbor = tiles[coord]
        if neighbor_direction == Direction.EAST:
            nodes[NodeRef.NORTHEAST] = neighbor.nodes[NodeRef.NORTHWEST]
            nodes[NodeRef.SOUTHEAST] = neighbor.nodes[NodeRef.SOUTHWEST]
            edges[EdgeRef.EAST] = neighbor.edges[EdgeRef.WEST]
        elif neighbor_direction == Direction.SOUTHEAST:
            nodes[NodeRef.SOUTH] = neighbor.nodes[NodeRef.NORTHWEST]
            nodes[NodeRef.SOUTHEAST] = neighbor.nodes[NodeRef.NORTH]
            edges[EdgeRef.SOUTHEAST] = neighbor.edges[EdgeRef.NORTHWEST]
```

说明：每块瓦片有 6 个顶点引用（N/NE/SE/S/SW/NW）和 6 个边引用（E/SE/SW/W/NW/NE）。先从已放置的邻居那里继承，剩下的才分配新 id（第 456–465 行）。我们的离线拓扑生成器可以用同样的思路，只是产出写成 Go 常量表。

### 4.3 走法生成按提示类型分派

`catanatron/catanatron/models/actions.py` 第 46–58 行：

```python
def generate_playable_actions(state: State) -> List[Action]:
    action_prompt = state.current_prompt
    color = state.current_color()

    if action_prompt == ActionPrompt.BUILD_INITIAL_SETTLEMENT:
        return settlement_possibilities(state, color, True)
    elif action_prompt == ActionPrompt.BUILD_INITIAL_ROAD:
        return initial_road_possibilities(state, color)
    elif action_prompt == ActionPrompt.MOVE_ROBBER:
        return robber_possibilities(state, color)
    elif action_prompt == ActionPrompt.PLAY_TURN:
        if state.is_road_building:
            return road_building_possibilities(state, color, False)
        actions = []
```

说明：PLAY_TURN 分支里，发展卡在掷骰前后都可以出（第 60–71 行）；没掷骰时只能 ROLL，掷过后才有建造、买卡、海上交易和 END_TURN（第 72–88 行）。注意 OFFER_TRADE 不在其中。

### 4.4 掷骰和偷牌：有动作记录时直接用记录里的结果

`catanatron/catanatron/apply_action.py` 第 268–276 行：

```python
def apply_roll(state: State, action: Action, action_record=None):
    key = player_key(state, action.color)
    state.player_state[f"{key}_HAS_ROLLED"] = True

    dices = (
        action_record.result if action_record is not None else roll_dice(state.random)
    )
    number = dices[0] + dices[1]
    action = Action(action.color, action.action_type, dices)
```

同文件第 354–365 行：

```python
def apply_move_robber(state: State, action: Action, action_record=None):
    (coordinate, robbed_color) = action.value
    robbed_resource = None
    if robbed_color is not None:
        robbed_resource = (
            action_record.result
            if action_record is not None
            else player_deck_random_select(state, robbed_color)
        )
        player_deck_draw(state, robbed_color, robbed_resource)
        player_deck_replenish(state, action.color, robbed_resource)
    state.board.robber_coordinate = coordinate
```

说明：这和"服务端把随机结果注入 Action"是同一个模式。区别在于我们注入的是**偷牌下标**而不是资源名，这样客户端提交的动作里不可能夹带"我要偷矿石"。

### 4.5 7 点弃牌按座位依次进行，每次一张

同文件第 316–331 行：

```python
def apply_discard(state: State, action: Action):
    discarded = action.value
    player_index = state.color_to_index[action.color]
    remaining = state.discard_counts[player_index]
    assert remaining > 0, "Trying to discard when not required"

    to_discard = freqdeck_from_listdeck([discarded])
    player_freqdeck_subtract(state, action.color, to_discard)
    state.resource_freqdeck = freqdeck_add(state.resource_freqdeck, to_discard)
    state.discard_counts[player_index] -= 1
    action = Action(action.color, action.action_type, discarded)

    if state.discard_counts[player_index] > 0:
        # state.current_player_index stays the same
        # state.current_prompt stays the same
        pass
```

说明：弃完一人后，第 333–348 行用 `range(state.current_player_index + 1, ...)` 找下一个需要弃牌的座位，全部弃完才进入 MOVE_ROBBER。应弃张数是 `num_cards // 2`，前提是手牌超过 `discard_limit`，默认 7（第 284 行）。我们改成同时弃、一次提交。

### 4.6 玩家交易：顺序询问，发起报价走特判通道

`catanatron/catanatron/game.py` 第 23–49 行（节选）：

```python
def is_valid_action(playable_actions, state: State, action: Action) -> bool:
    """True if its a valid action right now. An action is valid
    if its in playable_actions or if its a OFFER_TRADE in the right time."""
    if action.action_type == ActionType.OFFER_TRADE:
        return (
            state.current_color() == action.color
            and state.current_prompt == ActionPrompt.PLAY_TURN
            and player_has_rolled(state, action.color)
            and is_valid_trade(action.value)
        )

    return action in playable_actions
```

`catanatron/catanatron/apply_action.py` 第 451–460 行：

```python
def apply_offer_trade(state: State, action: Action):
    state.is_resolving_trade = True
    state.current_trade = (*action.value, state.current_turn_index)

    # go in seating order; order won't matter because of "acceptees hook"
    state.current_player_index = next(
        i for i, c in enumerate(state.colors) if c != action.color
    )  # cant ask yourself
    state.current_prompt = ActionPrompt.DECIDE_TRADE
    return ActionRecord(action=action, result=None)
```

说明：报价是一个 10 元组，前 5 个是给出的、后 5 个是索要的，各按木、砖、羊、麦、矿排列（`enums.py` 第 96–103 行）。其他人依次 ACCEPT 或 REJECT。应答方只有在手里有对方要的牌时才能接受（`actions.py` 第 92–101 行）。全员拒绝就回到 PLAY_TURN，有人接受就进入 DECIDE_ACCEPTEES，由发起者 CONFIRM 其中一人或 CANCEL（`actions.py` 第 102–115 行）。没有还价，没有超时，bot 从不发起。

### 4.7 最长路：枚举所有起点的 DFS

`catanatron/catanatron/models/board.py` 第 355–385 行：

```python
def longest_acyclic_path(board: Board, node_set: Set[int], color: Color):
    paths = []
    for start_node in node_set:
        # do DFS when reach leaf node, stop and add to paths
        paths_from_this_node = []
        agenda: List[Tuple[int, Any]] = [(start_node, [])]
        while len(agenda) > 0:
            node, path_thus_far = agenda.pop()

            able_to_navigate = False
            for neighbor_node in STATIC_GRAPH.neighbors(node):
                edge = tuple(sorted((node, neighbor_node)))

                # Must travel on a friendly road.
                if not board.is_friendly_road(edge, color):
                    continue

                # Can't expand past an enemy node.
                if board.is_enemy_node(neighbor_node, color):
                    continue

                if edge not in path_thus_far:
                    agenda.append((neighbor_node, path_thus_far + [edge]))
                    able_to_navigate = True

            if not able_to_navigate:  # then it is leaf node
                paths_from_this_node.append(path_thus_far)

        paths.extend(paths_from_this_node)

    return max(paths, key=len)
```

说明：思路是"按边去重的 DFS"，这是对的。但 `edge not in path_thus_far` 是列表查找，Go 里换成位集即可。挑战者需要至少 5 条且严格大于当前持有者才能拿走（`board.py` 第 231–233 行）。

### 4.8 最大骑士和隐藏分卡

`catanatron/catanatron/state_functions.py` 第 258–267 行：

```python
def buy_dev_card(state: State, color, dev_card):
    key = player_key(state, color)

    assert state.player_state[f"{key}_SHEEP_IN_HAND"] >= 1
    assert state.player_state[f"{key}_WHEAT_IN_HAND"] >= 1
    assert state.player_state[f"{key}_ORE_IN_HAND"] >= 1

    state.player_state[f"{key}_{dev_card}_IN_HAND"] += 1
    if dev_card == VICTORY_POINT:
        state.player_state[f"{key}_ACTUAL_VICTORY_POINTS"] += 1
```

说明：分卡永远不"打出"，只计入 `ACTUAL_VICTORY_POINTS`；公开的 `VICTORY_POINTS` 不包含它。发展卡牌堆是 14 骑士、2 丰收、2 道路建设、2 垄断、5 分卡，共 25 张（`decks.py` 第 68–76 行）。最大骑士的判定在同文件第 46–69 行：至少 3 张，挑战者严格多于持有者才换人。

### 4.9 价值函数的权重（分层量级）

`catanatron/catanatron/players/value.py` 第 22–39 行：

```python
DEFAULT_WEIGHTS = {
    # Where to place. Note winning is best at all costs
    "public_vps": 3e14,
    "production": 1e8,
    "enemy_production": -1e8,
    "num_tiles": 1,
    # Towards where to expand and when
    "reachable_production_0": 0,
    "reachable_production_1": 1e4,
    "buildable_nodes": 1e3,
    "longest_road": 10,
    # Hand, when to hold and when to use.
    "hand_synergy": 1e2,
    "hand_resources": 1,
    "discard_penalty": -5,
    "hand_devs": 10,
    "army_size": 10.1,
}
```

说明：产出的多样性奖励是"非零资源种类数 × 4 × 0.02778"（第 126–139 行）。`hand_synergy` 由"离城市还差几张"和"离村庄还差几张"归一化后合成（第 78–88 行）。只有在没有可建点时，道路长度的权重才从 0.1 升到 10（第 103–105 行）。注释写的是 "For now, the base value function only considers 1 enemy player."（第 150 行）

### 4.10 搜索时对随机动作的概率展开

`catanatron/catanatron/players/tree_search_utils.py` 第 74–83 行：

```python
    elif action.action_type == ActionType.ROLL:
        results = []
        for roll in range(2, 13):
            outcome = (roll // 2, math.ceil(roll / 2))

            option_action = Action(action.color, action.action_type, outcome)
            option_game = game.copy()
            option_game.execute(option_action, validate_action=False)
            results.append((option_game, number_probability(roll)))
        return results
```

说明：AlphaBeta 把掷骰展开成 11 种点数和、按概率加权，买发展卡按"自己看不到的牌"的组成展开，偷牌按 5 种资源各 1/5 展开（第 46–118 行）。这是一个期望极小化（expectiminimax）的简化版。我们的 v1 不需要。

### 4.11 回放测试和隐藏信息投影

`tests/test_replay.py` 第 1–7 行：

```python
"""Replaying a game from its action log.

Every random outcome the engine produces is recorded in the ActionRecord --
the dice, the stolen resource, the drawn development card -- so a game can be
rebuilt by re-applying its log rather than by re-running the players. That is
what makes it safe to store a game as a document plus a log.
"""
```

`catanatron/catanatron/serialization.py` 第 366–371 行：

```python
    view = dict(doc)
    view["development_listdeck"] = dict(
        sorted(Counter(doc["development_listdeck"]).items())
    )
    view["game"] = {k: v for k, v in doc["game"].items() if k != "seed"}
    view.pop("random_state", None)
```

说明：后面的第 375–394 行按视角把其他人的手牌压成总数，并删掉 `ACTUAL_VICTORY_POINTS`。

### 4.12 反面教材：bot 和引擎共用一个 RNG

`catanatron/catanatron/state.py` 第 165–167 行：

```python
        state_copy = State([], None, initialize=False)
        # Shared by reference: simulations on copies must advance the same stream.
        state_copy.random = self.random
```

说明：`RandomPlayer.decide` 用的是 `game.state.random.choice`（`models/player.py` 第 126–127 行）。`ValueFunctionPlayer` 对 ROLL 和 BUY_DEVELOPMENT_CARD 做前瞻时，会真的从这个流里掷骰、抽牌。所以换一种 bot，同一个种子后面的骰子序列就不一样了。我们要求 bot 纯函数、不碰随机数，正是为了避开这一点。

### 4.13 bot 强度和性能（作者自述，未复现）

`documentation/advanced/making-catanatron-stronger.md` 第 13–21 行 [4]：

| Player | % of wins in 1v1 games | num games |
| --- | --- | --- |
| AlphaBeta(n=2) | 80% vs ValueFunction | 25 |
| ValueFunction | 90% vs GreedyPlayouts(n=25) | 25 |
| GreedyPlayouts(n=25) | 100% vs MCTS(n=100) | 25 |
| MCTS(n=100) | 60% vs WeightedRandom | 15 |
| WeightedRandom | 60% vs Random / 50% vs VictoryPoint | 1000 |
| VictoryPoint | 60% vs Random | 1000 |

注意：前四行样本只有 15–25 局，置信区间很宽。表头说 "running 1000 (when possible) 1v1 games"，但实际只有后两行做到了。

一手原文引语：

- "Catanatron is a high-performance simulator and strong AI player for Settlers of Catan. You can run thousands of games in the order of seconds." [1]（README 第 8 行）
- "Run thousands of Catan games per minute between different bots." [2]
- "copying a game is a matter of copying a Python dictionary of primitives, which is much faster. This and other performance optimizations made us achieve millisecond speeds for each game." [5]（第 65 行）
- "~50% time is move generation and ~50% is state mutation." [5]（第 71 行）
- "running 100 simulations takes ~3 seconds per turn. Too slow to suggest it's worth exploring more." [5]（第 151 行）；Medium 原文："MCTS by itself doesn't seem to be a way to" 超人水平 [3]
- ValueFunction 的 3 人局结果：`ValueFunctionPlayer:ORANGE(value_fn=base_fn)  [991]` [5]（第 54 行）
- 开发日志，1000 局随机对局："AVG Ticks: 959.049 … AVG Turns: 275.261 … AVG Duration: 0.18782643032073976"；"So each player makes around 70 decisions per game." [6]（第 378–387 行）。这是历史数字，对应哪个版本**待核实**。按这个数字算，单线程大约每秒 5 局，和官网"每分钟数千局"对不上，后者可能是多进程或较新版本的结果，**待核实**。
- "AB2 takes 0.01 seconds per tick." [6]（第 409 行）
- "1000s games w/CPython3.9 took 2m52s and 1000s games w/PyPy3.7 took 1m52s" [6]（第 191 行）
- 分支因子："around ~5 branches, and very few times something huge like 279 branches" [6]（第 358 行）

## 5. 截图与参考图

本节不下载图片，只列出仓库里的图（URL 都锁定到上面的 commit）。

- 图 1：节点编号图 `docs/source/_static/node-ids.png`。https://raw.githubusercontent.com/bcollazo/catanatron/ecf931181b9a65bb4116a2153fb78c16f1438e00/docs/source/_static/node-ids.png 。我直接看过这张图：19 块六边形，顶点编号 0–53。中心瓦片的顶点是 0–5，然后一圈圈往外分配，最外圈到 53。可以看出编号是按瓦片放置顺序自增的，不是按几何位置排的。我们的 Go 拓扑表可以照它画一张对照图放进 `docs/`，方便调试。
- 图 2：瓦片编号图 `docs/source/_static/tile-ids.png`。https://raw.githubusercontent.com/bcollazo/catanatron/ecf931181b9a65bb4116a2153fb78c16f1438e00/docs/source/_static/tile-ids.png 。我看过：中心是 0，第一圈 1–6，第二圈 7–18，配色按资源类型区分，是电路板风格。
- 图 3：Web UI 截图 https://raw.githubusercontent.com/bcollazo/catanatron/main/docs/source/_static/CatanatronUI.png （README 第 72 行引用）。按文件名推测是浏览器里的对局界面，具体布局**待核实**，本次没有打开。
- 图 4：CLI 模拟动图 https://raw.githubusercontent.com/bcollazo/catanatron/main/docs/source/_static/cli.gif （README 第 19 行引用），展示 `catanatron-play` 批量模拟时的胜场统计条。
- 图 5：性能剖析图 `docs/source/_static/CatanatronSpeed.png`（BLOG_POST 第 67–71 行引用），说明文字是 100 局 4 人随机对局的耗时分布。
- 图 6：博弈树示意 `docs/source/_static/CatanGameTree.png`，以及 playouts 估值示例 `docs/source/_static/playouts-example.png`（BLOG_POST 第 142–149 行，"Orange wins 691 / 1000 games played at random from here"）。
- 在线可玩版本：https://www.catanatron.com （官网导航里的链接 [2]，本次没有打开）。

## 6. 参考资料

1. Catanatron GitHub 仓库（README，commit ecf931181b9a65bb4116a2153fb78c16f1438e00）：https://github.com/bcollazo/catanatron
2. Catanatron 官方文档首页：https://docs.catanatron.com
3. Bryan Collazo，《5 Ways NOT to Build a Catan AI》，Medium，2021-08-25：https://medium.com/@bcollazo2010/5-ways-not-to-build-a-catan-ai-e01bc491af17
4. Making Catanatron Stronger（AI 排行榜）：https://github.com/bcollazo/catanatron/blob/ecf931181b9a65bb4116a2153fb78c16f1438e00/documentation/advanced/making-catanatron-stronger.md
5. 仓库内博客原稿 docs/BLOG_POST.md：https://github.com/bcollazo/catanatron/blob/ecf931181b9a65bb4116a2153fb78c16f1438e00/docs/BLOG_POST.md
6. 开发日志 docs/RESULTS_LOG.md：https://github.com/bcollazo/catanatron/blob/ecf931181b9a65bb4116a2153fb78c16f1438e00/docs/RESULTS_LOG.md
7. GitHub API 仓库元数据（star、fork、许可证 GPL-3.0、建仓日期）：https://api.github.com/repos/bcollazo/catanatron
8. Szita、Chaslot、Spronck，《Monte-Carlo Tree Search in Settlers of Catan》（WeightedRandom 的灵感来源，BLOG_POST 引用）：https://www.researchgate.net/publication/220716999_Monte-Carlo_Tree_Search_in_Settlers_of_Catan
9. 六边形立方坐标（`coordinate_system.py` 第 9 行注释引用）：https://math.stackexchange.com/questions/2254655/hexagon-grid-coordinate-system
10. Catan 基础规则（RulesPal 整理版，螺旋放数字、跳过沙漠；只看到搜索摘要）：https://rulespal.com/catan/rulebook
11. Catan: New World 规则（"红色数字不得相邻"出现在这个变体里；只看到搜索摘要）：https://ultraboardgames.com/catan/new-world.php

> 核实说明：
> - [10][11] 只看了搜索摘要。官方基础版"变体布置"里 6/8 的确切措辞没有拿到原文，**待核实**。
> - "官方螺旋保证 6/8 不相邻"是我用独立脚本复刻 Catanatron 螺旋算法后得出的结论（19 种沙漠位置均为 0 次），没有运行它的原代码，**待核实**。
> - 银行资源不足的例外规则、最长路平局和截断规则与官方的差异、道路端点被对手村庄占据时的计长方式，都是只读代码的推断，**待核实**。
> - 交易报价不校验发起方手牌也是只读代码的推断，没有运行验证。
> - 性能数字来自不同时期的开发日志，版本和硬件都不明，**待核实**，也不能和 Go 实现直接比较。
