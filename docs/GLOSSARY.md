# Glossary (English ↔ Simplified Chinese)

The words a player reads in the Android app, in both languages, tied to the concepts of
[GAME-RULES.md](GAME-RULES.md). The app's strings follow this table: `android/app/src/main/res/values/strings.xml`
(English) and `values-zh-rCN/strings.xml` (Simplified Chinese). To change a term, change it here first, then
everywhere it appears in both files. The workpackage that added the Chinese UI is WP8 in
[WORKPACKAGES.md](WORKPACKAGES.md); how languages work in the app is in [android/README.md](../android/README.md),
*Languages*.

**Choosing the Chinese words.** Chinese board-game players already share a vocabulary for this family of games
(the community rule guides and online clubs use 砖块, 木材, 羊毛, 小麦, 矿石, 村庄, 城市, 道路, 强盗, 最长道路, 发展卡).
We use those everyday words, so a player needs no new terms, but the same IP rule as in English applies
([research/README.md](../research/README.md), *IP 备注*): no official product name, card title or rulebook copy.
Where our English already departs from the official names (*Road builder*, *Invention*, *grain*), the Chinese
follows our English, not the official edition.

**Style.** Plain spoken Mandarin, short enough for a landscape phone: a button is a verb phrase of 2–4 characters,
a status line fits the banner's width (about 7 characters per line). Full-width punctuation (，：。？！（）), a
space between Chinese and Latin letters or digits (`第 3 轮`, `60 秒`), none before or after full-width punctuation.
Lists join with 、 (`list_separator`). Numbers stay Arabic. Proper names (CatIsland, players' nicknames, bot names
from the server such as *Bot 1*, licence names, artwork titles and authors) are never translated.

## Resources (GAME-RULES §2.2, §4)

| Engine id | English | 简体中文 | Note |
|---|---|---|---|
| `brick` | brick | 砖块 | |
| `lumber` | lumber | 木材 | |
| `wool` | wool | 羊毛 | |
| `grain` | grain | 谷物 | 小麦 is the common player word; 谷物 matches our *grain* and the *Fields* terrain |
| `ore` | ore | 矿石 | |
| (unknown card) | card | 卡牌 | a hidden card, e.g. one stolen from someone else |
| resource card | card(s) | 资源卡 / 张 | counted with 张: `2 张砖块` |

## Terrain (§2.2; shown in the credits)

| Engine id | English | 简体中文 |
|---|---|---|
| `forest` | Forest | 森林 |
| `pasture` | Pasture | 牧场 |
| `fields` | Fields | 农田 |
| `hills` | Hills | 丘陵 |
| `mountains` | Mountains | 山脉 |
| `desert` | Desert | 沙漠 |
| number token | number token | 数字标记 |
| port (`generic` / resource) | 3:1 port / 2:1 port | 3:1 港口 / 2:1 港口 |

## Pieces and building (§2.3, §7)

| Engine id | English | 简体中文 | Note |
|---|---|---|---|
| `road` | road | 道路 | |
| `settlement` | settlement | 村庄 | counted with 座 |
| `city` | city | 城市 | counted with 座; *upgrade* = 升级 |
| vertex | corner | 路口 | where settlements stand (`选个路口放村庄`) |
| edge | path | 边 | where roads go (`选一条边放道路`) |
| build | Build | 建造 | `建造道路`, `免费建造道路` |
| place (setup) | Place | 放置 | `放置村庄` |
| piece | piece | 棋子 | `这种棋子已经用完了` |
| pieces left | n left / none left | 剩 n / 已用完 | |

## Development cards (§8)

| Engine id | English | 简体中文 | Note |
|---|---|---|---|
| development card | development card / dev card | 发展卡 | the dock's *Cards n* button is `发展卡 n` |
| `knight` | Knight | 骑士 | |
| `road_building` | Road builder | 筑路 | our name, not the official card title |
| `invention` | Invention | 发明 | our name, not the official card title |
| `monopoly` | Monopoly | 垄断 | |
| `victory_point` | Victory point | 胜利点 | the card: 胜利点卡 |
| play a card | Play | 打出 | |
| buy a card | bought | 买了 | |
| development deck | deck | 牌堆 | `牌堆已空` |

## Turn, dice and the robber (§1, §3, §5)

| Concept | English | 简体中文 | Note |
|---|---|---|---|
| turn | turn | 回合 | one player's turn |
| round | round | 轮 | every seat once; `第 3 轮，共 60 轮` |
| `max_rounds` | round limit | 轮数上限 | |
| setup (snake draft) | Setup · pass n of 2 | 开局 · 第 n/2 轮 | |
| `roll` | Roll dice / rolled 8 | 掷骰子 / 掷出 8 点 | |
| production | harvest / collect | 产出 / 获得 | the production show: `你掷出 8 点`, `Bot 2 获得 1 张矿石` |
| roll of 7 | Seven | 七点 | `七点：没有产出，强盗出动` |
| `discard` | Discard | 弃牌 / 弃 n 张 | |
| robber | robber | 强盗 | *move the robber* = 移动强盗 |
| steal (`victim`) | Rob / took a card | 抢 / 抢走一张牌 | |
| `end_turn` | End turn | 结束回合 | |
| turn timer | turn timer | 回合计时 | tiers: Quick 快速, Standard 标准, Relaxed 宽松, Long 长考; `60 秒/回合` |
| auto-played | Auto / played by the server | 托管 / 服务器替你行动 | |
| victory point (score) | VP | 分 | `3 分` (the score shown beside a name) |

## Trade (§6)

| Concept | English | 简体中文 | Note |
|---|---|---|---|
| supply | supply | 资源库 | the finite stock of §2.3; `库存 13` on the bank sheet |
| supply trade (`bank_trade`) | Bank / trade with the bank | 银行 / 与银行交易 | rates `4:1`, `3:1`, `2:1` unchanged |
| rate | rate | 比例 | `你的最佳比例：3:1` |
| offer (`propose_trade`) | Offer / offer to all players | 交易 / 向大家提议 / 提议 | the dock button is 交易 |
| counter-offer | Counter-offer | 还价 | |
| accept / decline | Accept / Decline | 接受 / 拒绝 | |
| `confirm_trade` | Trade with … | 与 … 成交 | |
| `cancel_trade` | Cancel offer / withdrew | 撤回提议 / 撤回了 | |

## Awards and the end (§9, §10)

| Concept | English | 简体中文 |
|---|---|---|
| longest route award | longest road | 最长道路 |
| largest army award | largest army | 最大骑士团 |
| winner | wins / You win! | 获胜 / 你赢了！ |
| `game_over` | Game over | 游戏结束 |

## Rooms, seats and the app

| Concept | English | 简体中文 |
|---|---|---|
| room | room | 房间 |
| room number / password | room number / password | 房间号 / 密码 |
| lobby (waiting room) | lobby | 大厅 |
| seat / open seat | seat / open seat | 座位 / 空座位 |
| host (room owner) | Host | 房主 |
| human player | Player | 玩家 |
| bot | Bot | 电脑 (the seat badge); bot names from the server stay as sent |
| you | You | 你 |
| home screen | Home | 主页 |
| profile / nickname | Profile / Nickname | 个人资料 / 昵称 |
| record | Games · Wins · Losses | 对局 · 胜 · 负 |
| settings | Settings | 设置 |
| sound effects (on / off) | Sound effects (On / Off) | 音效（开 / 关） |
| language | Language: System / English / 简体中文 | 语言：跟随系统 / English / 简体中文 |
| credits | Art credits | 美术鸣谢 |
| sign in / sign out | Sign in / Sign out | 登录 / 退出登录 |
| reconnecting | Reconnecting… | 正在重新连接… |
