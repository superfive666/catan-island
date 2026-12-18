# 05 · 写实美术方向与可商用素材源调研

> 调研日期：2026-12-17。类型：美术方向与素材 sourcing（不是单一竞品）。范围：给 v0.1.0 之后的美术升级定方向，并找出能**合法打包进
> APK** 的写实素材，选好、下载、入库。本阶段不改任何游戏功能代码。素材文件在 [assets/05-art/](assets/05-art/)，逐文件的来源、
> 作者、许可证和下载日期见 [assets/05-art/CREDITS.md](assets/05-art/CREDITS.md)。和其他报告不同：竞品截图仍然只链接、不入库；
> 本篇入库的只有许可证核实过的 CC0 / 公有领域 / CC BY 素材。

## 1. 游戏与团队简介

**对象。** 本篇研究"现代数字桌游的高级感从哪来，我们能用哪些免费素材做出来"。参照物有三组：

1. **本仓库竞品报告里的画质标杆。** 只有 Catan Universe 的美术被明确称赞：官方介绍说 "The authentic graphics of this
   true-to-the-original implementation bring a real gaming table feeling to your screen"，差评里也常见 "It looks great"
   （[01-catan-universe.md](01-catan-universe.md) §2 ③）。Colonist 和 BGA 的界面是平面图标风，报告里称赞的是交易与回合 UX，
   不是画面（[02](02-colonist-io.md) §5、[04](04-boardgamearena-catan.md) §5）。所以竞品里**没有一家**是"写实材质 + 光影"的标杆，
   这块要往竞品之外找。
2. **monopoly 项目的研究资料**（同一作者的姊妹项目，`monopoly/research/`）。用户点名"那些游戏美术做得很好"：
   Mario Party（12）、Mario Kart（04）、Kena（05）、Genshin（09）、Astro Bot（07）等。它们的角色造型是风格化的，但画面高级的原因是
   **物理光照下的真实材质**（见第 2 节拆解）。本项目要拿的是这一层，不拿卡通造型。
3. **免费素材库。** Poly Haven、ambientCG、Wikimedia Commons，以及被排除的 Kenney、OpenGameArt、Unsplash / Pexels 直连等（第 2 节）。

**现状诊断（逐张看 `docs/screenshots/`，2400×1080 横屏）。** 一句话：全部是 Material 3 默认组件加 4–5 个平涂色块，画面里没有一种
材质、一个光源、一处阴影。

| 截图 | 现在是什么样 | 差在哪 |
|---|---|---|
| `android-board-midgame.png` | 19 格平涂六边形，每格只有一个小符号区分地形（三条横线、三个三角、三个圆点）；数字是白底圆片配 Roboto；海是整屏纯色深蓝；港口是米色圆片"3:1 / 2:1"，用一根细线连到岸边；棋子是平面五边形房子和粗线段道路；强盗是剪影小人；骰子是白色圆角方块 | 没有材质、没有光影、没有厚度。森林、牧场两种绿只靠明度区分；丘陵红和城市红棋子撞色。棋盘只占屏宽约 1/3，左右大片纯色空白，没有"桌面"和"海"的空间感。整体是信息图，不是游戏桌 |
| `android-setup.png` | 同上，合法落点用黄色圆点标出 | 高亮是平面圆点，没有发光或景深层次 |
| `android-trade.png` / `android-trade-offer.png` | 右侧米色面板；手牌是 5 个纯色方块加数字和英文小字（brick / lumber / wool / grain / ore）；对手状态是红色"declines"、蓝色"waiting"标签；底部浮条显示报价 | 资源没有图像，只能靠颜色和小字认（lumber 深绿和 wool 浅绿容易看混）；面板是 Material 默认样式，像设置页，不像牌桌 |
| `android-home.png` | 左侧深蓝纯色上写 "Welcome, mira" 和战绩；右侧米色面板三个药丸按钮 | 没有任何场景、标题画或品牌元素，打开 App 的第一眼最单薄 |
| `android-lobby.png` | 同样的蓝 + 米双色，座位是 4 张纯色圆角卡片 | 同上，等人时没有可看的东西 |
| `android-results.png` | 4 行排名纯色卡片 + 右侧一个黄色五角星和 "Bot 2 wins" | 终局没有庆祝感；资源仍是纯色小方块 |
| `landing-desktop.png` | Logo 是平涂六边形拼图；页面里的截图就是上面这些 | 落地页的第一印象和 App 一样平 |

**用户诉求。** "真实画质的游戏"：一眼眼前一亮，想玩下去；写实材质、光影、高级感；明确不要卡通 / 扁平。

## 2. 它最出色的是什么、为什么好

### 2.1 标杆画面为什么显得"高级"

对照 monopoly `research/assets/` 里已下载的参考图（只看画面，不看玩法）：

- **材质有物理差异。** `04-mario-kart-1.png`：同一张图里有哑光橡胶轮胎、高光塑料气球、金属排气管，三种表面的反光各不相同。
  `12-mario-party-1.jpg`：铁轨下的木枕有木纹和磨损，岩壁是带层理的砂岩，沙地有颗粒。**观感上的"真"主要来自材质，不来自造型。**
- **统一的光源和接触阴影。** Mario Kart 车下有柔和的接触阴影；Kena 宣传图（`05-kena-1.jpg`）里，Rot 小精灵的黑色绒毛靠微弱的
  边缘高光和地面 AO 才看得出体积。Kena 报告的结论是"手调光照"（monopoly README 05）。
- **纵深。** Mario Party 用斜俯视镜头加远景虚化，棋盘是放在场景里的物体，不是贴在屏幕上的图。
- **画质分档。** Genshin 报告（monopoly 09）的做法是三档画质，低端机也能跑。我们的素材要能降档：1024 贴图可以降到 512。

落到本项目：**写实不等于 3D 引擎。** 一张 2D 横屏棋盘，只要每格是真实材质、有统一的左上主光、六边形有厚度和投影、海面有层次，
观感就会从"信息图"变成"桌面上的实物"。这正是 Catan Universe 被称赞的 "real gaming table feeling"。

### 2.2 素材源评估（逐个核实许可证原文）

| 来源 | 许可证（核实原文） | 写实程度 | 结论 |
|---|---|---|---|
| **Poly Haven**（polyhaven.com） | CC0 1.0。许可页："Anyone can then use the work in any way and for any purpose, including commercial purposes" [1]。API 条款 §2.5："CC0 assets carry no attribution requirement whatsoever, now or ever" [2]。**例外**：网站 ToS §4.2 写明 "Asset example renders" 等网站内容不是 CC0 [3]，所以缩略图和预览渲染图不能用 | 扫描级 PBR（漫反射 / 法线 / AO / 粗糙度，最高 8K）；有航拍地表系列、HDRI 天空、CC0 3D 模型（`ship_pinnace`、`modular_wooden_pier`、`fir_tree_01`、`pine_tree_01`、`boulder_01` 等） | **主力**。地形、码头木板、UI 木纹和皮革、天空都用它 |
| **ambientCG**（ambientcg.com） | CC0 1.0："You can copy, modify, distribute and perform the assets, even for commercial purposes … You can include the raw files in your project, for example a video game." [4] | PBR 材质 2000+ 种；有 Poly Haven 没有的：`Moss002`（俯视像树冠）、`Logs001`、`TreeEnd`（带透明通道的原木切片）、`Ivory`、`Paper`、`Rope`、`Metal048`（粗糙黄铜） | **主力**。森林、牧场、数字 token、骰子材质、羊皮纸、黄铜 |
| **Wikimedia Commons** | 逐文件不同。用 API 读每个文件的 `LicenseShortName` 和描述页许可模板；只收 CC0 / PD / CC BY，**排除 CC BY-SA、NC、ND** | 真实照片。CC0 库里没有的东西（海水、羊、麦穗、矿石、砖垛、柴堆）只能在这里找 | **补位**。资源卡 5 张、海面 2 张 |
| Kenney（kenney.nl） | CC0 | 卡通 / 低多边形 / 扁平 | **按风格排除**。许可证干净，但正是用户拒绝的风格 |
| OpenGameArt | 每个作品许可证不同，CC-BY-SA、GPL 很常见 | 多为像素或手绘风 | **不用**。没有写实级的成套资源 |
| Unsplash / Pexels 直连 | 自有许可证，不是 CC0；Unsplash 2017-06 起改用自有许可证（Commons `{{Unsplash}}` 模板据此只接收此前发布的图） | 写实照片 | **不直连**。只用 Commons 上 2017-06 前已按 CC0 转存的 2 张（柴堆、海滩），日期见 CREDITS |
| Sketchfab 上的 CC0 / CC BY 模型 | 逐模型不同 | 从写实到风格化都有 | 本次未逐个核实，**待核实**；下一阶段做 3D 道具时再看 |

### 2.3 选型结论：每个类别用什么、为什么、什么许可证

体积是入库 WebP 的实际字节数。贴图从 2K 原图缩放；"烘焙光照"指用该素材**自带**的 CC0 法线 / AO 贴图，按左上主光算一遍明暗，
写进颜色图，这样 2D 渲染不加 shader 也有起伏（例如沙漠的沙纹原本只在法线贴图里，颜色图几乎是一张平的灰）。

> **2026-12-18 更新：** 试玩后按可辨性重做了资源美术，森林、牧场、丘陵三种地形和木材、砖两张卡换了素材，其余做了调色。下表
> 保留当时的选型记录；现行素材、许可和加工以 [assets/05-art/CREDITS.md](assets/05-art/CREDITS.md) 的"2026-12-18 重做"一节为准。

| 类别 | 文件 | 选了谁 | 许可证 | 体积 | 为什么选它 |
|---|---|---|---|---|---|
| 森林 | `terrain/forest.webp` | ambientCG Moss002 | CC0 | 378 KB | 1024 缩略后像俯视的树冠；Poly Haven 的 `forest_leaves_*` 是林下落叶，俯视读不出"森林" |
| 牧场 | `terrain/pasture.webp` | ambientCG Grass004 | CC0 | 465 KB | 草色明亮、有疏密变化，和森林的深绿拉得开 |
| 农田 | `terrain/fields.webp` | Poly Haven Reed Roof 04（调成麦金色） | CC0 | 526 KB | **替代品**。CC0 库里没有俯视麦田；芦苇屋顶的纤维走向和缩小后的麦田最像，调色后读作金色田地。见"缺口" |
| 丘陵 | `terrain/hills.webp` | Poly Haven Red Laterite Soil Stones（调成陶土红） | CC0 | 399 KB | 红土带碎石，直接对应"出砖的黏土地" |
| 山地 | `terrain/mountains.webp` | Poly Haven Aerial Rocks 02 | CC0 | 303 KB | 航拍岩壁加苔藓，层理清楚；偏冷灰，和金色农田、红色丘陵分得开 |
| 沙漠 | `terrain/desert.webp` | Poly Haven Aerial Beach 01（调成暖沙色） | CC0 | 181 KB | 航拍沙纹；烘焙法线后沙纹才显出来 |
| 海域（外海） | `board/sea-open.webp` | Commons "Palm-fringed beach (Unsplash)" 的海水部分 | CC0 | 210 KB | CC0 材质库都没有水面。这张是俯拍的碧绿海水，有自然的深浅渐变，2048×1092 正好铺满横屏棋盘背景 |
| 海域（近岸） | `board/sea-shallow.webp` | Commons "Black sea water near Fiolent 2009" | 公有领域 | 151 KB | 清水下的卵石，可做海岸线一圈浅水带 |
| 港口 | `board/port-planks.webp`、`board/port-rope.webp` | Poly Haven Old Planks 02、ambientCG Rope001 | CC0 | 24 + 38 KB | 码头木板和缆绳的材质。港口的"实物"（栈桥、小船）还缺，见下 |
| 数字 token | `board/token-wood.webp` | ambientCG TreeEnd005（颜色 + 透明度合成） | CC0 | 68 KB | 现成的原木切片圆片，带年轮和裂纹；数字由 App 用衬线字体"刻"上去 |
| 骰子 | `board/dice-ivory.webp` | ambientCG Ivory002A | CC0 | 2 KB | 只有**材质**。没有可用的写实成品骰子图，见"缺口" |
| 资源卡 · 木材 | `cards/lumber.webp` | Commons "Log pile (Unsplash)" | CC0 | 120 KB | 满幅的劈柴截面，暖色，缩小后仍一眼认出 |
| 资源卡 · 砖 | `cards/brick.webp` | Commons "Bricks storage.JPG" | CC0 | 74 KB | 码放整齐的旧红砖，满幅；裁掉了上方的涂鸦墙 |
| 资源卡 · 羊毛 | `cards/wool.webp` | Commons "Sheep on Pasture in Voigtland, Germany" | 公有领域 | 121 KB | 近景的羊和厚羊毛，绿草衬底 |
| 资源卡 · 谷物 | `cards/grain.webp` | Commons "Ripe wheat ears" | **CC BY 4.0**（须署名） | 74 KB | 金色麦穗特写，是所有候选里质感最好的一张；没有同等质量的 CC0 替代 |
| 资源卡 · 矿石 | `cards/ore.webp` | Commons "Nanisivik Ore" | **CC BY 2.0**（须署名） | 94 KB | 灰黑带金属光泽的矿石标本，和红砖色区分明显；CC0 的铁矿标本（GeoDIL）是锈红色，会和砖撞色 |
| UI · 面板木 | `ui/wood-walnut.webp` | Poly Haven Black Walnut Veneer 01 | CC0 | 17 KB | 深胡桃木，做右侧操作坞和桌面边框 |
| UI · 皮革 | `ui/leather-brown.webp` | Poly Haven Brown Leather | CC0 | 32 KB | 玩家面板、弹窗底 |
| UI · 羊皮纸 | `ui/paper-parchment.webp` | ambientCG Paper005 | CC0 | 5 KB | 日志、交易单、提示卡底纹 |
| UI · 黄铜 | `ui/brass-rough.webp` | ambientCG Metal048C | CC0 | 14 KB | 主按钮、计时器、边框描边 |
| 天空 · 白天 | `backdrop/sky-day.webp` | Poly Haven HDRI Kloofendal 43d Clear (Pure Sky) 的色调映射 JPG | CC0 | 14 KB | 首页 / 大厅背景；只取上半球，下半球是合成地面，不能用 |
| 天空 · 黄昏 | `backdrop/sky-dusk.webp` | Poly Haven HDRI Qwantani Dusk 2 (Pure Sky) | CC0 | 13 KB | 结算页，暖色更有收尾感 |

**合计**：23 个可打包文件，3,401,748 B（约 3.24 MB），其中地形 6 张占 2.2 MB。另有 1 张情绪板 `preview-island.webp`（203 KB，
不打包）。当前 APK 2.2 MB，全部打进去后约 5.5 MB 量级（WebP 不会被 APK 再压缩，估算值，以实际构建为准）。

### 2.4 缺口（宁缺毋滥）

| 缺什么 | 现状 | 备选方案 |
|---|---|---|
| **写实成品骰子图** | Commons 的骰子照片都是透视角度的单张（CC BY / CC0 都有），做不成 6 个点面的贴图；CC0 库里没有骰子 | 首选：App 内用 `dice-ivory` 材质画圆角立方体，点用内凹阴影画（Compose Canvas）。次选：下一阶段用 Blender 无头渲染 6 个面 |
| **港口实物**（栈桥、小帆船） | 只有木板、缆绳材质 | Poly Haven 的 CC0 模型 `ship_pinnace`、`modular_wooden_pier` 离线渲染成小图。本机没有 Blender，本阶段没做 |
| **地形上的立体道具**（树、羊、山峰、麦垛） | 只有平面贴图，缺"微缩模型"的立体感 | 同上：CC0 模型 `fir_tree_01`、`pine_tree_01`、`boulder_01`、`rock_moss_set_01` 离线渲染成带阴影的精灵图，按格撒放 |
| **俯视麦田无缝贴图** | 用调色的芦苇屋顶替代（见上表） | 继续找 CC0 航拍麦田；或下一阶段在 Blender 里用麦秆散布渲染一张 |
| **可平铺 / 动态海面** | `sea-open` 是不可平铺的照片 | 横屏棋盘背景一张就够；要动起来就叠一层低频法线扰动（AGSL，Android 13+），低端机关掉 |
| **棋子**（定居点、城市、道路、强盗） | 不在本次清单内 | 用木材材质按玩家色上漆（像实体桌游的木质棋子），或同样离线渲染 |
| **字体** | ~~现在是系统 Roboto~~ 已解决（2026-12-17）：Cinzel Regular / Bold，SIL OFL 1.1，许可证原文已核实并入库（[CREDITS.md](assets/05-art/CREDITS.md) "fonts/"） | 正文仍用系统无衬线体保证小字号可读 |

## 3. 对本项目的具体借鉴建议

> 原则：本节是下一阶段（实装）的美术规格起点，数值要在真机上调。素材已入库，实装时把要用的文件复制进 Android 的
> `res/drawable-nodpi/`（由 wp/android 做），不在本阶段动 `android/`。

1. **方向：暖光下实木桌面上的一座写实微缩岛。** 横屏全幅：深胡桃木桌面做外框，`sea-open` 铺满棋盘区，岛居中。统一一个左上主光
   （和贴图烘焙的光向一致：方向 (-0.45, 0.45, 0.77)），所有物体的投影都朝右下。
2. **六边形要有厚度。** 每格用对应地形贴图填充，外加 6–8 dp 的侧边（同一贴图压暗 40%，模拟切面），底部投影：模糊半径 12 dp，
   偏移 (6, 8) dp，不透明度 45%。格与格之间留 2 dp 的米色细缝，像拼好的实物板块。参考 `preview-island.webp`：只换了贴图，还没加
   厚度和投影，已经比现状强很多。
3. **地形必须一眼分得清。** 色相已经在加工时拉开：金色农田、陶土红丘陵、冷灰山地、暖沙沙漠、深绿森林、亮绿牧场。另外每格保留
   一个小图标（树 / 羊 / 麦穗 / 砖 / 矿镐），照顾色弱玩家，不能只靠颜色。
4. **数字 token = 原木圆片。** `token-wood` 缩放到格宽的 38%，数字用衬线粗体，深褐色"刻字"（内阴影 1 dp）；6 和 8 用深红，字号放大
   15%。概率点刻在数字下方。
5. **港口。** 先用 `port-planks` 画一段伸进海里的栈桥，`port-rope` 做系船柱；比例牌（3:1 / 2:1 + 资源小图）做成挂在栈桥头的
   羊皮纸小旗。小船精灵等离线渲染后再加。
6. **骰子。** 用 `dice-ivory` 材质在 App 内画：圆角 18%，点内凹，顶面亮、两个侧面分别压暗 15% / 30%，下方接触阴影。掷骰动画仍然
   遵守"≤1.5 s、不阻塞输入"（WORKPACKAGES WP2）。
7. **资源卡。** 竖版牌：照片满幅放在上 70%，下 30% 是羊皮纸条，写资源名、画图标；外框 2 dp 黄铜描边；牌角圆角 6%。手牌区
   不再用纯色方块。CC BY 的两张（谷物、矿石）**必须**在 App 的 Credits 页和落地页署名（作者、标题、链接、许可证、"已裁切"）。
8. **UI 面板。** 右侧操作坞：胡桃木底 + 黄铜描边；玩家卡：皮革底；日志、交易单：羊皮纸底；主按钮（掷骰、结束回合）：黄铜，
   按下时内阴影。Material 组件只保留交互逻辑，外观全部换成材质。
9. **背景与场景。** 首页、大厅用 `sky-day` 加海平线；结算页换 `sky-dusk`，赢家的名字用黄铜大字。首页右侧按钮区不再是纯色米白面板。
10. **画质分档。** 地形贴图 1024 是"高"档；内存小于 4 GB 的机器加载时降采样到 512（"标准"档），并关掉动态海面。参考 monopoly
    报告 09 的三档思路。
11. **立体道具走离线渲染。** 3D 引擎（Filament / SceneView）会明显增加 APK 体积和复杂度。建议保持 2D Compose，下一阶段写一个
    Blender 无头脚本，把 CC0 模型按同一主光渲染成带透明通道的精灵图，入库前同样走 CREDITS 登记。
12. **IP 边界不变。** 所有素材都是通用的自然材质和照片，不含任何官方卡面、Logo 或地图排布；文案仍用 CatIsland 和通用词
    （README "IP 备注"）。

## 4. 证据素材

本报告没有代码片段。证据是许可证原文、文件元数据和本地加工结果。

### 许可证原文（2026-12-17 抓取）

- Poly Haven 许可页 [1]："Once the creator or a subsequent owner of a work applies CC0 to a work, the work is no longer his or
  hers in any meaningful sense under copyright law. Anyone can then use the work in any way and for any purpose, including
  commercial purposes"
- Poly Haven 网站 ToS §4.1–4.2 [3]："All content on this website, excluding the CC0 assets themselves, is protected by
  intellectual property laws …" 举例包括 "Asset example renders"。→ 缩略图不能用，本次只用资产贴图文件。
- Poly Haven API ToS §2.4 [2]：调用 API 要带能识别软件的 User-Agent（本次用 `CatIsland-art-sourcing/1.0`）；§2.5：署名要求只针对
  "use of the live API service"，"does not apply to the CC0 assets themselves once downloaded"。
- ambientCG [4]："You can copy, modify, distribute and perform the assets, even for commercial purposes, all without asking
  permission. You can include the raw files in your project, for example a video game." 以及 "You don't need to give credit"。

### Commons 逐文件核实

用 Commons API（`prop=imageinfo|revisions`）读每个文件的 `LicenseShortName`、`Artist` 和描述页许可模板 [5]：

| 文件 | 许可证 | 模板 | 作者 | 原图 SHA-1 与下载文件比对 |
|---|---|---|---|---|
| Log pile (Unsplash).jpg | CC0 | `{{Unsplash}}` | Patrick Tomasso | 一致 |
| Bricks storage.JPG | CC0 | `{{self\|Cc-zero}}` | Artur Andrzej | 一致 |
| Sheep on Pasture in Voigtland, Germany.jpg | Public domain | `{{PD-self}}` | Straktur | 原图地址持续 429，改下 Commons 生成的 1920px 版本，无法比对 |
| Ripe wheat ears.jpg | CC BY 4.0 | `{{self\|cc-by-4.0}}` | Jazzmaster1997 | 同上 |
| Nanisivik Ore.jpg | CC BY 2.0 | `{{cc-by-2.0}}` | Mike Beauregard | 一致 |
| Palm-fringed beach (Unsplash).jpg | CC0 | `{{Unsplash}}` | Lance Asper | 一致 |
| Black sea water near Fiolent 2009 G1.jpg | Public domain | `{{PD-self}}` | George Chernilevsky | 一致 |

筛选方式：检索脚本直接丢弃 CC BY-SA / NC / ND 和非 JPEG/PNG 的结果，剩下的再人工看图。被放弃的例子：GeoDIL 的 CC0 铁矿标本是
锈红色，会和砖撞色；"Turquoise waters of the Aegean Sea…"（CC BY 2.0）画质好，但
`Palm-fringed beach` 是 CC0 且是正俯视，优先后者。

### 加工可复现

`assets/05-art/tools/process.py` 列出每个输出文件的原始文件、裁切框、尺寸、压缩质量、是否烘焙光照、调色参数。本次在原始文件上
重跑一遍，23 个输出与入库文件**逐字节一致**。地形调色参数：

| 地形 | R / G / B 增益 | 亮度 |
|---|---|---|
| 农田 | 1.30 / 1.08 / 0.55 | ×1.25 |
| 沙漠 | 1.18 / 1.02 / 0.78 | ×1.12 |
| 丘陵 | 1.25 / 0.88 / 0.70 | ×1.20 |
| 山地 | 0.94 / 0.98 / 1.06 | ×1.05 |

第一版情绪板没做调色时，农田（芦苇纹理）和山地都是灰褐色，几乎分不出来，沙漠是冷灰色。调色后六种地形分开了，所以上表这一步是
必需的。

## 5. 截图与参考图

- **情绪板（本项目自制，已入库）：** [assets/05-art/preview-island.webp](assets/05-art/preview-island.webp)。19 格岛，地形用
  `terrain/*`，海用 `sea-open`，数字片用 `token-wood`，数字是系统 Georgia 字体（仅演示）。地形与数字排布是随手写的，不是官方
  地图。还没有六边形厚度、投影和立体道具，那是第 3 节的实装内容。
- **现状截图：** `docs/screenshots/` 下 8 张（v0.1.0 版，之后已从工作树移除、由 `android-v2-*` 取代；原图见 git 提交 `91a3f1e`），逐张诊断见第 1 节。
- **monopoly 参考图（姊妹仓库 `monopoly/research/assets/`，不复制进本仓库）：** `04-mario-kart-1.png`（材质对比与接触阴影）、
  `05-kena-1.jpg`（绒毛细节与柔和 AO）、`12-mario-party-1.jpg`（木枕、砂岩、沙地材质与斜俯视纵深）。版权归原权利人，只作研究对照。
- **竞品画面（只链接）：** Catan Universe 界面图 https://www.catan.com/sites/default/files/2021-05/CATAN_Universe_Screen1.png
  （01 报告 §5 图 8，画面未逐一查看）；BGA 对局图 https://www.catan.com/sites/default/files/2022-07/CATAN_BGA_Screen_EN_1_sm.jpg
  （04 报告 §5 图 1，平面图标风，作为"不要做成这样"的对照）。
- **素材原始页面：** 每个文件的 Poly Haven / ambientCG / Commons 页面见 [CREDITS.md](assets/05-art/CREDITS.md)。

## 6. 参考资料

1. Poly Haven, License. https://polyhaven.com/license （2026-12-17 抓取）
2. Poly Haven, Public API Terms of Service. https://github.com/Poly-Haven/Public-API/blob/master/ToS.md （2026-12-17 抓取）
3. Poly Haven, Terms of Service（随 https://polyhaven.com/license 页面数据一起下发的 ToS 全文，§4 Intellectual Property）
4. ambientCG, License. https://docs.ambientcg.com/license/ （2026-12-17 抓取）
5. Wikimedia Commons API（`action=query&prop=imageinfo|revisions&iiprop=extmetadata|sha1`），各文件描述页见 CREDITS.md
6. Poly Haven Public API：`https://api.polyhaven.com/assets?t=textures|hdris|models`、`/files/<id>`、`/info/<id>`（目录、文件地址与作者）
7. ambientCG API v2：`https://ambientcg.com/api/v2/full_json?type=Material`（目录与标签）；下载 `https://ambientcg.com/get?file=<id>_2K-JPG.zip`
8. 本仓库 research/01-catan-universe.md、02-colonist-io.md、04-boardgamearena-catan.md 的第 2、5 节
9. monopoly 仓库 research/README.md 及 04、05、09、12 号报告与 `assets/` 参考图
