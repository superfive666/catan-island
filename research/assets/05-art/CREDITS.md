# 素材许可清单（CREDITS）

本目录是 [research/05-realistic-art-sourcing.md](../../05-realistic-art-sourcing.md) 选定、可以打包进 APK 的写实风美术素材。
每个 `.webp` 都由下表的原始文件经 [tools/process.py](tools/process.py) 裁切、缩放、压缩得到；部分素材还用原素材自带的
法线 / AO 贴图烘焙了左上主光，或做了调色（见"加工"列；调色参数在 `tools/process.py` 的 `GRADE` 表）。加工后的文件仍适用原始
许可证。

- **下载日期：** 2026-12-17；2026-12-18 资源美术重做（可辨性）换入的素材标注为 2026-12-18，见下方"2026-12-18 重做"。
- **许可证准入：** 只收 CC0、公有领域（PD）和 CC BY（2.0 / 4.0）。CC BY-SA、NC、ND、"仅限个人使用"、来源不明的一律不收。
- **署名义务：** CC0 / PD 不要求署名（仍在此记录）。**CC BY 的 2 个文件（`cards/grain.webp`、`cards/ore.webp`）在 App
  内和落地页上必须署名**：作者、标题、原始链接、许可证名称和链接，并注明"已裁切、缩放"（`grain.webp` 自 2026-12-18 起还
  注明"并调色"）。App 内的署名页已实装（首页 / 个人页 → "Art credits"，`android/.../ui/credits/ArtCredits.kt` 与本表
  逐条对应）；落地页的 Credits 段（`web/index.html`）同样署名。
- **不入 APK 的文件：** `preview-island.webp` 是用本目录素材拼的情绪板（方向演示），只用于研究文档，不打包进 APK。
  `tools/` 是加工脚本，同样不打包。
- **未下载的内容：** Poly Haven 网站上的缩略图和示例渲染图**不是** CC0（见其 Terms of Service §4.2），本目录一张都没用，
  只用了资产本身的贴图文件。

## 许可证原文出处

| 来源 | 许可证 | 原文要点（核实于 2026-12-17） | 链接 |
|---|---|---|---|
| Poly Haven | CC0 1.0 | 许可页："Anyone can then use the work in any way and for any purpose, including commercial purposes"；API ToS §2.5："CC0 assets carry no attribution requirement whatsoever, now or ever." | https://polyhaven.com/license ，https://github.com/Poly-Haven/Public-API/blob/master/ToS.md |
| ambientCG | CC0 1.0 | "You can copy, modify, distribute and perform the assets, even for commercial purposes, all without asking permission. You can include the raw files in your project, for example a video game." | https://docs.ambientcg.com/license/ |
| Wikimedia Commons | 逐文件 | 每个文件都按描述页的许可模板和 `LicenseShortName` 元数据核实过，见下表"许可证"列 | 各文件描述页 |

## 逐文件清单

### terrain/ — 六边形地形（1024×1024，可平铺）

| 文件 | 体积 | 来源 / 原始文件 | 作者 | 许可证 | 加工 |
|---|---|---|---|---|---|
| `terrain/forest.webp` | 153,028 B | Poly Haven **Pine Bark** https://polyhaven.com/a/pine_bark ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/pine_bark/pine_bark_diff_2k.jpg （SHA-1 `ebfd0a8e0290d5db2a65a791d3a2215ea2bc6667`；+ `_nor_gl_2k`、`_ao_2k`）。2026-12-18 下载 | Dimitrios Savva | CC0 1.0 | 烘焙光照；压暗并去红成原木棕（R×1.00 G×0.86 B×0.70，亮度×0.80，饱和度×0.85）；2K→1024。木材走"棕色树皮/原木"方向，和牧场的绿草彻底分开 |
| `terrain/pasture.webp` | 475,704 B | ambientCG **Grass005** https://ambientcg.com/view?id=Grass005 ，下载 https://ambientcg.com/get?file=Grass005_2K-JPG.zip （`_Color` SHA-1 `bc3762d038db13b37de2c74508a331bf27040fdd`；+ `_NormalGL`、`_AmbientOcclusion`）。2026-12-18 下载 | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线 + AO 光照；提亮成嫩草绿（R×1.00 G×1.06 B×0.80，亮度×1.20，饱和度×1.10）；2K→1024 |
| `terrain/fields.webp` | 550,580 B | Poly Haven **Reed Roof 04** https://polyhaven.com/a/reed_roof_04 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/reed_roof_04/reed_roof_04_diff_2k.jpg （另用同目录 `_nor_gl_2k.jpg`、`_ao_2k.jpg`） | Rob Tuytel | CC0 1.0 | 烘焙光照；调成麦金色（R×1.30 G×1.10 B×0.55，亮度×1.36；2026-12-18 提亮，拉开与牧场的明度）；2K→1024。**替代品**：芦苇屋顶纹理冒充麦田，见报告"缺口" |
| `terrain/hills.webp` | 276,354 B | Poly Haven **Large Red Bricks** https://polyhaven.com/a/large_red_bricks ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/large_red_bricks/large_red_bricks_diff_2k.jpg （SHA-1 `c9e963fb644f280ef2068eb7f45926cbc4103778`；+ `_nor_gl_2k`、`_ao_2k`）。2026-12-18 下载 | Rob Tuytel | CC0 1.0 | 烘焙光照；更红更饱和（R×1.12 G×0.92 B×0.85，亮度×0.92，饱和度×1.15）；2K→1024。App 内放大到每格几层砖（`TerrainLook.span`），让砌缝在桌面尺寸下可读 |
| `terrain/mountains.webp` | 388,378 B | Poly Haven **Aerial Rocks 02** https://polyhaven.com/a/aerial_rocks_02 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/aerial_rocks_02/aerial_rocks_02_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Rob Tuytel | CC0 1.0 | 烘焙光照；去饱和成冷灰（R×0.92 G×0.98 B×1.12，亮度×1.68，饱和度×0.35；2026-12-18 改，原先偏黄褐、和新的原木棕接近，现提亮到牧场与麦田之间）；2K→1024 |
| `terrain/desert.webp` | 233,180 B | Poly Haven **Aerial Beach 01** https://polyhaven.com/a/aerial_beach_01 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/aerial_beach_01/aerial_beach_01_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Rob Tuytel | CC0 1.0 | 烘焙光照（沙纹来自法线）；调成浅沙色（R×1.12 G×1.04 B×0.88，亮度×1.52，饱和度×0.9；2026-12-18 提亮，成为最亮的地形，和麦田拉开）；2K→1024 |

### board/ — 海域、港口、数字 token、骰子

| 文件 | 体积 | 来源 / 原始文件 | 作者 | 许可证 | 加工 |
|---|---|---|---|---|---|
| `board/sea-open.webp` | 215,278 B | Wikimedia Commons **File:Palm-fringed beach (Unsplash).jpg** https://commons.wikimedia.org/wiki/File:Palm-fringed_beach_(Unsplash).jpg ；原图 https://upload.wikimedia.org/wikipedia/commons/e/e4/Palm-fringed_beach_%28Unsplash%29.jpg （SHA-1 `ed38afa8d175e6348c397b90d099852f7a7a576e`，2120×3768） | Lance Asper（Unsplash `lance_asper`，原始页 https://unsplash.com/photos/FZTDjJsjG8s ） | CC0 1.0（Commons `{{Unsplash}}` 模板；2016-10-24 发布，早于 Unsplash 2017-06 改用自有许可证） | 只取下方 30% 的海水区域（俯拍），缩放到 2048×1092；不可平铺 |
| `board/sea-shallow.webp` | 154,120 B | Wikimedia Commons **File:Black sea water near Fiolent 2009 G1.jpg** https://commons.wikimedia.org/wiki/File:Black_sea_water_near_Fiolent_2009_G1.jpg ；原图 https://upload.wikimedia.org/wikipedia/commons/6/64/Black_sea_water_near_Fiolent_2009_G1.jpg （SHA-1 `f72dbbaf0788941edaed4b2aad4ee96e7d08f023`） | George Chernilevsky | 公有领域（`{{PD-self}}`） | 取中间方形，缩放到 1024×1024；近岸浅水，不可平铺 |
| `board/port-planks.webp` | 24,998 B | Poly Haven **Old Planks 02** https://polyhaven.com/a/old_planks_02 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/old_planks_02/old_planks_02_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Rob Tuytel | CC0 1.0 | 烘焙光照，2K→512 |
| `board/port-rope.webp` | 38,880 B | ambientCG **Rope001** https://ambientcg.com/view?id=Rope001 ，下载 https://ambientcg.com/get?file=Rope001_2K-JPG.zip （`_Color`、`_NormalGL`） | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线光照，2K→512 |
| `board/token-wood.webp` | 69,754 B | ambientCG **TreeEnd005** https://ambientcg.com/view?id=TreeEnd005 ，下载 https://ambientcg.com/get?file=TreeEnd005_2K-JPG.zip （`_Color` + `_Opacity`） | ambientCG（Lennart Demes） | CC0 1.0 | 颜色图 + 透明度图合成带 alpha 的原木圆片，裁到外接方形，512×512 |
| `board/dice-ivory.webp` | 2,022 B | ambientCG **Ivory002A** https://ambientcg.com/view?id=Ivory002A ，下载 https://ambientcg.com/get?file=Ivory002A_2K-JPG.zip （`_Color`、`_NormalGL`） | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线光照，2K→512。只是骰子的**材质**，不是成品骰子图 |

### cards/ — 五种资源卡图（640×800，4:5 竖版）

| 文件 | 体积 | 来源 / 原始文件 | 作者 | 许可证 | 加工 |
|---|---|---|---|---|---|
| `cards/lumber.webp` | 158,368 B | Wikimedia Commons **File:Stack of spruce logs near Wernigerode, Germany – front view C (portrait).jpg** https://commons.wikimedia.org/wiki/File:Stack_of_spruce_logs_near_Wernigerode,_Germany_%E2%80%93_front_view_C_(portrait).jpg ；下载的是 1920px 版本 https://upload.wikimedia.org/wikipedia/commons/thumb/9/91/Stack_of_spruce_logs_near_Wernigerode%2C_Germany_%E2%80%93_front_view_C_%28portrait%29.jpg/1920px-Stack_of_spruce_logs_near_Wernigerode%2C_Germany_%E2%80%93_front_view_C_%28portrait%29.jpg （SHA-1 `2f7c91478ff9e7aa540a25783e8d9533d63edc6b`；原图 3024×4032，SHA-1 `1ce673a1dc8e4c3723432dade4fedee821b0dde9`）。2026-12-18 下载 | Profpcde | CC0 1.0（Commons `LicenseShortName` = CC0） | 裁中间一片锯口朝外的原木端面，调成暖棕（R×1.00 G×0.80 B×0.60，亮度×0.72），640×800。圆形年轮截面 + 深棕，与砖卡的矩形砌块 + 红色在形状和明度上都分开 |
| `cards/brick.webp` | 98,206 B | Wikimedia Commons **File:Red Bricks Stack on Sidewalk of Lane 212, Section 5, Minsheng East Road, Taipei 20160829.jpg** https://commons.wikimedia.org/wiki/File:Red_Bricks_Stack_on_Sidewalk_of_Lane_212,_Section_5,_Minsheng_East_Road,_Taipei_20160829.jpg ；下载的是 1920px 版本（`/thumb/3/31/…/1920px-…`，SHA-1 `345e214df0ef5ac4d2958afef0e340f74499b11b`；原图 4928×3264，SHA-1 `7104c988bc8706f3beced936e2b5e05a66127b6b`）。2026-12-18 下载 | 玄史生 | CC0 1.0（Commons `LicenseShortName` = CC0） | 只裁砖垛（去掉街道和人行道），调得更红（R×1.06 G×0.84 B×0.78，亮度×0.86，饱和度×1.25），640×800 |
| `cards/wool.webp` | 125,600 B | Wikimedia Commons **File:Sheep on Pasture in Voigtland, Germany.jpg** https://commons.wikimedia.org/wiki/File:Sheep_on_Pasture_in_Voigtland,_Germany.jpg ；下载的是 Commons 生成的 1920px 版本 https://upload.wikimedia.org/wikipedia/commons/thumb/0/0f/Sheep_on_Pasture_in_Voigtland%2C_Germany.jpg/1920px-Sheep_on_Pasture_in_Voigtland%2C_Germany.jpg （原图地址当天持续返回 HTTP 429；原图 SHA-1 `b5805cfbffaad17d093117cf8978a16a2a4ab240`） | Straktur | 公有领域（`{{PD-self}}`） | 2026-12-18 改裁：林线以下、草地占多数的一群羊（原先只裁两只羊、白羊毛占满画面），草色略提（R×1.00 G×1.04 B×0.92，亮度×1.04，饱和度×1.15），640×800。羊毛卡走"绿草地 + 白羊"方向 |
| `cards/grain.webp` | 93,962 B | Wikimedia Commons **File:Ripe wheat ears.jpg** https://commons.wikimedia.org/wiki/File:Ripe_wheat_ears.jpg ；下载的是 1920px 版本 https://upload.wikimedia.org/wikipedia/commons/thumb/2/2a/Ripe_wheat_ears.jpg/1920px-Ripe_wheat_ears.jpg （原因同上；原图 SHA-1 `53e55be2c610970209478ed41f5b2091d75dc101`） | Jazzmaster1997 | **CC BY 4.0**（`{{self\|cc-by-4.0}}`），https://creativecommons.org/licenses/by/4.0/ | 中间 4:5 裁切，提亮偏金黄（R×1.06 G×1.10 B×0.78，亮度×1.42，饱和度×0.95；2026-12-18 改，原先偏暗橙、和新的红砖卡在红绿色弱视角下接近），640×800。**需署名**，署名页注明"裁剪、缩放并调色" |
| `cards/ore.webp` | 95,806 B | Wikimedia Commons **File:Nanisivik Ore.jpg** https://commons.wikimedia.org/wiki/File:Nanisivik_Ore.jpg ；原图 https://upload.wikimedia.org/wikipedia/commons/4/4d/Nanisivik_Ore.jpg （SHA-1 `4450aa46a3d8ad6638cf3d56af4f3a5d9153b602`，1573×995；Flickr 原题 "Nanisivik Ore"） | Mike Beauregard | **CC BY 2.0**（`{{cc-by-2.0}}`），https://creativecommons.org/licenses/by/2.0/ | 裁到矿石主体，640×800。**需署名** |

### ui/ — 面板与按钮的材质（512×512，可平铺）

| 文件 | 体积 | 来源 / 原始文件 | 作者 | 许可证 | 加工 |
|---|---|---|---|---|---|
| `ui/wood-walnut.webp` | 17,472 B | Poly Haven **Black Walnut Veneer 01** https://polyhaven.com/a/black_walnut_veneer_01 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/black_walnut_veneer_01/black_walnut_veneer_01_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Jenelle van Heerden | CC0 1.0 | 烘焙光照，2K→512 |
| `ui/leather-brown.webp` | 32,456 B | Poly Haven **Brown Leather** https://polyhaven.com/a/brown_leather ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/brown_leather/brown_leather_albedo_2k.jpg （API 的 Diffuse 项指向此文件；+ `_nor_gl_2k`、`_ao_2k`） | Rob Tuytel | CC0 1.0 | 烘焙光照，2K→512 |
| `ui/paper-parchment.webp` | 5,284 B | ambientCG **Paper005** https://ambientcg.com/view?id=Paper005 ，下载 https://ambientcg.com/get?file=Paper005_2K-JPG.zip （`_Color`、`_NormalGL`） | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线光照（褶皱），2K→512 |
| `ui/brass-rough.webp` | 14,620 B | ambientCG **Metal048C** https://ambientcg.com/view?id=Metal048C ，下载 https://ambientcg.com/get?file=Metal048C_2K-JPG.zip （`_Color`、`_NormalGL`） | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线光照，2K→512 |

### backdrop/ — 天空背景（2048×922）

| 文件 | 体积 | 来源 / 原始文件 | 作者 | 许可证 | 加工 |
|---|---|---|---|---|---|
| `backdrop/sky-day.webp` | 13,750 B | Poly Haven HDRI **Kloofendal 43d Clear (Pure Sky)** https://polyhaven.com/a/kloofendal_43d_clear_puresky ；资产自带的色调映射 JPG https://dl.polyhaven.org/file/ph-assets/HDRIs/extra/Tonemapped%20JPG/kloofendal_43d_clear_puresky.jpg | Greg Zaal | CC0 1.0 | 只取等距柱状图上半球中带太阳的一段（x 30–80%，y 5–50%），缩放到 2048×922 |
| `backdrop/sky-dusk.webp` | 12,924 B | Poly Haven HDRI **Qwantani Dusk 2 (Pure Sky)** https://polyhaven.com/a/qwantani_dusk_2_puresky ；色调映射 JPG https://dl.polyhaven.org/file/ph-assets/HDRIs/extra/Tonemapped%20JPG/qwantani_dusk_2_puresky.jpg | Greg Zaal（拍摄）、Jarod Guest（处理） | CC0 1.0 | 取 x 25–75%，y 10–55%，缩放到 2048×922 |

### fonts/ — 标题、按钮与数字 token 的衬线字体（SIL OFL 1.1）

| 文件 | 体积 | 来源 / 原始文件 | 作者 | 许可证 | 加工 |
|---|---|---|---|---|---|
| `fonts/Cinzel-Regular.ttf` | 66,996 B（SHA-1 `fd86503d060e273018c190cad83ba605cc5937ac`） | GitHub **googlefonts/Cinzel** commit `dd598495b0fb2ad84270d5cc75d642d2f1e8eabf`，https://raw.githubusercontent.com/googlefonts/Cinzel/dd598495b0fb2ad84270d5cc75d642d2f1e8eabf/fonts/ttf/Cinzel-Regular.ttf （Google Fonts 目录 `ofl/cinzel/METADATA.pb`：designer "Natanael Gama"，license "OFL"） | Natanael Gama，The Cinzel Project Authors | SIL OFL 1.1，原文 `fonts/OFL.txt`（取自同一 commit 的 `OFL.txt`）。要点：可随软件捆绑、嵌入、再分发和销售，条件是每份副本附带版权声明和许可证全文，且字体不得单独出售；Reserved Font Name 为 "Cinzel Decorative"（我们未改字体、也未使用该名） | 未修改。打包进 APK 为 `res/font/cinzel_regular.ttf`，许可证全文为 `res/raw/cinzel_ofl.txt`，Credits 页可展开阅读 |
| `fonts/Cinzel-Bold.ttf` | 68,768 B（SHA-1 `a23277759d8ccdaf60438389c8a329f640e65c13`） | 同上，`fonts/ttf/Cinzel-Bold.ttf` | 同上 | 同上 | 未修改。打包为 `res/font/cinzel_bold.ttf` |
| `fonts/OFL.txt` | 4,486 B | 同一 commit 的 `OFL.txt`（核实于 2026-12-17） | — | — | 原文 |

### 其他

| 文件 | 体积 | 说明 | 许可证 |
|---|---|---|---|
| `preview-island.webp` | 202,850 B | 情绪板：用上面的 `terrain/*`、`board/sea-open.webp`、`board/token-wood.webp` 拼的 19 格岛（由 `tools/mock.py` 生成；数字用系统 Georgia 字体只做演示）。地形和数字的排布是随手写的，不是任何官方地图。**不打包进 APK。** | 继承所用素材（全部 CC0） |
| `tools/process.py`、`tools/mock.py` | — | 加工脚本，本项目自写。用法：把上述原始文件按 `ph/`、`acg/<资产>_2K-JPG/`、`commons/` 放进一个**单独的空目录**，运行 `python tools/process.py <源目录> <输出目录>`（依赖 Pillow、numpy）。Commons 文件按下载到的名字放（1920px 版本带 `1920px-` 前缀）；缺哪个源文件就跳过哪个输出，所以只放本次要重做的源也能跑。 | 随仓库 |

## 合计

| 类别 | 文件数 | 体积 |
|---|---|---|
| terrain | 6 | 2,077,224 B（≈1.98 MB） |
| board | 6 | 505,052 B（≈0.48 MB） |
| cards | 5 | 571,942 B（≈0.55 MB） |
| ui | 4 | 69,832 B（≈0.07 MB） |
| backdrop | 2 | 26,674 B（≈0.03 MB） |
| fonts | 2 + 许可证 | 135,764 B + 4,486 B（≈0.13 MB） |
| **可打包合计** | **25 + 许可证** | **3,386,488 B（≈3.23 MB）**（2026-12-18 重做前 3,541,998 B，−155,510 B） |
| preview（不打包） | 1 | 202,850 B |

## 2026-12-18 重做（资源可辨性）

所有者试玩反馈：砖不够红；木头和草（森林 / 牧场）在桌面上分不清。本次按"并排盲认"的标准重做资源美术：每种资源在
**色相、明度、纹理轮廓**三个维度上都和其他资源拉开，色弱或强光下只剩明度和纹理时也能认出。

| 资源 | 卡片（640×800） | 地形（1024） | 明度（地形均值，0–255） | 纹理 / 轮廓 |
|---|---|---|---|---|
| 木材 | 原木端面，深棕 | 松树皮，深棕 | 53（最暗） | 圆形年轮 / 竖向树皮裂纹 |
| 砖 | 红砖垛，砖红 | 红砖砌体，砖红 | 78 | 矩形砌块 + 浅色砌缝 |
| 羊毛 | 草地上的羊群，嫩绿 + 白 | 细草坪，嫩绿 | 106 | 均匀细草 + 羊的轮廓 |
| 矿石 | 不变（方铅矿） | 岩石，浅冷灰 | 120 | 碎石块面 |
| 谷物 | 麦穗，亮金 | 麦秆，金黄 | 133 | 斜向麦秆 |
| （沙漠） | — | 浅沙 | 175（最亮） | 风成沙纹 |

代码绘制的配色（`IslandPalette.terrain`，纹理未解码前的平涂和港口 / 卡片兜底色）同步换成同一套色相，明度顺序与上表一致；
森林格原先叠加的绿色树冠高光已去掉。资源小图标（砖块、树、羊、麦穗、镐）本身是单色剪影、形状互不相同，未改。

**已移除、不再打包的素材**（原条目已在上表中替换；许可证本来都是 CC0 / PD，无署名义务遗留）：

| 原文件 | 原来源 | 作者 | 许可证 | 替换原因 |
|---|---|---|---|---|
| `terrain/forest.webp` | ambientCG **Moss002** https://ambientcg.com/view?id=Moss002 | ambientCG（Lennart Demes） | CC0 1.0 | 绿色苔藓冒充树冠，和牧场同为绿色 |
| `terrain/pasture.webp` | ambientCG **Grass004** https://ambientcg.com/view?id=Grass004 | ambientCG（Lennart Demes） | CC0 1.0 | 偏暗的橄榄绿，和森林明度接近 |
| `terrain/hills.webp` | Poly Haven **Red Laterite Soil Stones** https://polyhaven.com/a/red_laterite_soil_stones | Amal Kumar | CC0 1.0 | 暗栗色泥土，灰度下和森林一样暗，看不出"砖" |
| `cards/lumber.webp` | Commons **Log pile (Unsplash)** https://commons.wikimedia.org/wiki/File:Log_pile_(Unsplash).jpg | Patrick Tomasso | CC0 1.0 | 浅色劈柴，和旧砖卡同为浅米色块状 |
| `cards/brick.webp` | Commons **Bricks storage.JPG** https://commons.wikimedia.org/wiki/File:Bricks_storage.JPG | Artur Andrzej | CC0 1.0 | 旧砖泛白偏米色，不够红 |

`preview-island.webp`（情绪板，不打包）仍是重做前的地形拼图，保留作研究文档的历史记录，未重新生成。
