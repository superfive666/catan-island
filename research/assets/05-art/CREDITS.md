# 素材许可清单（CREDITS）

本目录是 [research/05-realistic-art-sourcing.md](../../05-realistic-art-sourcing.md) 选定、可以打包进 APK 的写实风美术素材。
每个 `.webp` 都由下表的原始文件经 [tools/process.py](tools/process.py) 裁切、缩放、压缩得到；部分素材还用原素材自带的
法线 / AO 贴图烘焙了左上主光，或做了调色（见"加工"列）。加工后的文件仍适用原始许可证。

- **下载日期：** 全部为 2026-12-17。
- **许可证准入：** 只收 CC0、公有领域（PD）和 CC BY（2.0 / 4.0）。CC BY-SA、NC、ND、"仅限个人使用"、来源不明的一律不收。
- **署名义务：** CC0 / PD 不要求署名（仍在此记录）。**CC BY 的 2 个文件（`cards/grain.webp`、`cards/ore.webp`）在 App
  内和落地页上必须署名**：作者、标题、原始链接、许可证名称和链接，并注明"已裁切、缩放"。App 内的署名页已实装
  （首页 / 个人页 → "Art credits"，`android/.../ui/credits/ArtCredits.kt` 与本表逐条对应）；落地页尚未展示这两张图，
  展示前需同样署名。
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
| `terrain/forest.webp` | 386,860 B | ambientCG **Moss002** https://ambientcg.com/view?id=Moss002 ，下载 https://ambientcg.com/get?file=Moss002_2K-JPG.zip （用 `_Color`、`_NormalGL`、`_AmbientOcclusion`） | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线 + AO 光照，2K→1024 |
| `terrain/pasture.webp` | 476,400 B | ambientCG **Grass004** https://ambientcg.com/view?id=Grass004 ，下载 https://ambientcg.com/get?file=Grass004_2K-JPG.zip （`_Color`、`_NormalGL`） | ambientCG（Lennart Demes） | CC0 1.0 | 烘焙法线光照，2K→1024 |
| `terrain/fields.webp` | 538,902 B | Poly Haven **Reed Roof 04** https://polyhaven.com/a/reed_roof_04 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/reed_roof_04/reed_roof_04_diff_2k.jpg （另用同目录 `_nor_gl_2k.jpg`、`_ao_2k.jpg`） | Rob Tuytel | CC0 1.0 | 烘焙光照；调成麦金色（R×1.30 G×1.08 B×0.55，亮度×1.25）；2K→1024。**替代品**：芦苇屋顶纹理冒充麦田，见报告"缺口" |
| `terrain/hills.webp` | 408,708 B | Poly Haven **Red Laterite Soil Stones** https://polyhaven.com/a/red_laterite_soil_stones ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/red_laterite_soil_stones/red_laterite_soil_stones_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Amal Kumar | CC0 1.0 | 烘焙光照；调成陶土红（R×1.25 G×0.88 B×0.70，亮度×1.20）；2K→1024 |
| `terrain/mountains.webp` | 310,096 B | Poly Haven **Aerial Rocks 02** https://polyhaven.com/a/aerial_rocks_02 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/aerial_rocks_02/aerial_rocks_02_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Rob Tuytel | CC0 1.0 | 烘焙光照；略偏冷灰（R×0.94 G×0.98 B×1.06，亮度×1.05）；2K→1024 |
| `terrain/desert.webp` | 185,304 B | Poly Haven **Aerial Beach 01** https://polyhaven.com/a/aerial_beach_01 ；文件 https://dl.polyhaven.org/file/ph-assets/Textures/jpg/2k/aerial_beach_01/aerial_beach_01_diff_2k.jpg （+ `_nor_gl_2k`、`_ao_2k`） | Rob Tuytel | CC0 1.0 | 烘焙光照（沙纹来自法线）；调成暖沙色（R×1.18 G×1.02 B×0.78，亮度×1.12）；2K→1024 |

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
| `cards/lumber.webp` | 122,690 B | Wikimedia Commons **File:Log pile (Unsplash).jpg** https://commons.wikimedia.org/wiki/File:Log_pile_(Unsplash).jpg ；原图 https://upload.wikimedia.org/wikipedia/commons/0/00/Log_pile_%28Unsplash%29.jpg （SHA-1 `44255479048336f5aa85f5264d7eb2d19dfca1ff`） | Patrick Tomasso（Unsplash `impatrickt`，原始页 https://unsplash.com/photos/CqgbxNGsf6Y ） | CC0 1.0（`{{Unsplash}}`；2017-04-10 发布，早于 2017-06 许可证变更） | 中间 4:5 裁切，缩放到 640×800 |
| `cards/brick.webp` | 75,280 B | Wikimedia Commons **File:Bricks storage.JPG** https://commons.wikimedia.org/wiki/File:Bricks_storage.JPG ；原图 https://upload.wikimedia.org/wikipedia/commons/a/a0/Bricks_storage.JPG （SHA-1 `781272badc456bc96c385c9bf0e55752a9b37239`） | Artur Andrzej | CC0 1.0（`{{self\|Cc-zero}}`） | 裁掉上方涂鸦墙和下方地面，只留砖垛；640×800 |
| `cards/wool.webp` | 124,146 B | Wikimedia Commons **File:Sheep on Pasture in Voigtland, Germany.jpg** https://commons.wikimedia.org/wiki/File:Sheep_on_Pasture_in_Voigtland,_Germany.jpg ；下载的是 Commons 生成的 1920px 版本 https://upload.wikimedia.org/wikipedia/commons/thumb/0/0f/Sheep_on_Pasture_in_Voigtland%2C_Germany.jpg/1920px-Sheep_on_Pasture_in_Voigtland%2C_Germany.jpg （原图地址当天持续返回 HTTP 429；原图 SHA-1 `b5805cfbffaad17d093117cf8978a16a2a4ab240`） | Straktur | 公有领域（`{{PD-self}}`） | 裁右下两只羊，640×800 |
| `cards/grain.webp` | 75,998 B | Wikimedia Commons **File:Ripe wheat ears.jpg** https://commons.wikimedia.org/wiki/File:Ripe_wheat_ears.jpg ；下载的是 1920px 版本 https://upload.wikimedia.org/wikipedia/commons/thumb/2/2a/Ripe_wheat_ears.jpg/1920px-Ripe_wheat_ears.jpg （原因同上；原图 SHA-1 `53e55be2c610970209478ed41f5b2091d75dc101`） | Jazzmaster1997 | **CC BY 4.0**（`{{self\|cc-by-4.0}}`），https://creativecommons.org/licenses/by/4.0/ | 中间 4:5 裁切，640×800。**需署名** |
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
| `tools/process.py`、`tools/mock.py` | — | 加工脚本，本项目自写。用法：把上述原始文件按 `ph/`、`acg/<资产>_2K-JPG/`、`commons/` 放进一个**单独的空目录**，运行 `python tools/process.py <源目录> <输出目录>`（依赖 Pillow、numpy）。 | 随仓库 |

## 合计

| 类别 | 文件数 | 体积 |
|---|---|---|
| terrain | 6 | 2,306,270 B（≈2.20 MB） |
| board | 6 | 505,052 B（≈0.48 MB） |
| cards | 5 | 493,920 B（≈0.47 MB） |
| ui | 4 | 69,832 B（≈0.07 MB） |
| backdrop | 2 | 26,674 B（≈0.03 MB） |
| fonts | 2 + 许可证 | 135,764 B + 4,486 B（≈0.13 MB） |
| **可打包合计** | **25 + 许可证** | **3,541,998 B（≈3.38 MB）** |
| preview（不打包） | 1 | 202,850 B |
