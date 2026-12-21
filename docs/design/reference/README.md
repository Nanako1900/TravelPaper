# 逐页视觉规格（网页版实测）

> 由 `frontend/scripts/visual-spec/` 自动生成，**不要手改**这个目录里的文件：改了网页就重新生成（见「怎样重新生成」）。这一页的说明文字在 `frontend/scripts/visual-spec/readme-text.md`。

给照着网页版做原生 iOS App 的人（[设计文档 §5](../2026-12-21-ios-app.md)、[任务书](../../prompts/ios/02-build-all.md)）。网页版在 390×844 的 WebKit 里用假数据跑出来，每个页面状态量出：

- `<页>--<状态>.png`：干净的截图，@2x（780 像素宽）。长页面截整页。
- `<页>--<状态>.annotated.png`：同一张图叠上编号的框，@1x。编号和规格表的 `#` 一一对应。
- `<页>--<状态>.md`：规格表，加这一页的布局和交互说明，最后列出「不是令牌的值」。
- `<页>--<状态>.json`：表里同样的数字，给脚本用（比如拿来和模拟器截图对位）。

81 个页面状态，24 个组件；整个目录约 23.3 MB。

数据全是虚构的「示例之旅」（雾川、星原；阿树、小禾、团团）。「今天」固定在 2026-12-01（周二）10:00（东京时间），出发是 12/10。

## 怎么读一张表

| 列               | 意思                                                                                                                                                                                                         |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `#`              | 编号，对应标注图上的数字。顺序就是页面里从上到下、从左到右的顺序                                                                                                                                             |
| 元素             | 它是什么（按钮、链接、卡片、标签、文字、输入框……）和它上面的字。括号里是状态（当前、选中、禁用）、图标大小、「含行内强调」（一段文字里有加粗或换色的片段）                                                   |
| x、y、宽、高     | 元素的外框，**CSS 像素 = iOS 的点**，从页面左上角量（整页坐标，滚动为 0 时）。吸附或固定的元素（底部导航、悬浮按钮）写的是它在 390×844 视口里的位置                                                          |
| 距父（上/左/右） | 到最近的、也列在表里的外层元素（写成 `#n`）外框的距离。它已经包含了父元素的边线和内边距，就是肉眼看到的距离                                                                                                  |
| 距前一个         | 和同一个父元素里紧挨着的前一个元素之间的空隙：先找正上方（左右有重叠）最近的那个，`↓12` 表示在它下面 12；正上方没有，就找同一行左边最近的，`→8` 表示在它右边 8；「叠在 #n 上」表示两者重叠（例如叠放的头像） |
| 内边距           | 元素自己的 padding，上/右/下/左。等于布局令牌的会注明（16 = 卡片内边距、20 = 页边距、12 = 卡片间距）                                                                                                         |
| 字               | 令牌名 `--text-*`、字号/行高、字重（常规 400、中 500、半粗 600、粗 700），以及等宽数字、居中等。不是令牌的字号写成「14px（无令牌）」                                                                         |
| 字色、背景、边线 | 换成令牌名，例如「墨 3 `--color-ink-3`」。`×0.6` 是透明度。边线写「宽度 颜色」，只有某几条边有时写「下 1 分隔线」                                                                                            |
| 圆角             | 令牌名和数值；「圆形/全圆」是 9999 或 50%                                                                                                                                                                    |
| 备注             | 重复（只量第一个，写出个数和间距）、吸附/固定、可横滑、flex/grid 的间隔、阴影、模糊、透明度、可点高度不足 44                                                                                                 |

表里只有「有意义的元素」：有自己的字、背景、边线，可以点，或者是卡片、列表行、导航栏、面板这类容器。纯包裹用的层不列。**同一种重复的东西**（时间线的每一条、照片格子、列表行、日期条的每一天）只量第一个，备注里写「重复 ×N（竖排，行间距 Y）」，其余照它做。如果重复的是一个不单列的外层块（例如预订清单的每一组「小节标题 + 卡片」），备注写在块里第一个元素上：「它所在的一整块（宽×高）重复 ×N，块与块之间 Y」，后面几块只看截图。重复只在结构完全相同时才合并：选中的那一个、带标签的那一条会单独列出。

一张表最多 60 行。更长的页面（旅书阅读页、账本）后面的部分省略了，表下面会写省略了多少，按截图和前面同样结构的行来做。

## 单位和令牌的约定

- 所有数字是 CSS 像素，网页里 1 像素 = iOS 的 1 点。截图是 @2x，所以在截图上量要除以 2。
- 颜色、字号、圆角都对照 [`frontend/src/styles/index.css`](../../../frontend/src/styles/index.css) 的 `@theme` 写成令牌名。原生的 `Theme/` 用同样的名字，照名字取值，不照十六进制。
- **换不成令牌的值**在每张表最后单列，是值得人注意的地方：要么是网页版自己写死的数（最常见的是 14px 的字、16px 的强调字、20px 的城市名），要么是网页的偏差。原生先照数字做，同时在下面「网页版自身的不一致」里看是不是已知问题。
- 字体：网页用的是系统字体（这台机器上是 SF 和苹方，没有装 Inter），所以字形和 iOS 上的系统字体是同一套，宽度基本一致。

## 怎样重新生成

```sh
cd frontend
npm ci                                       # 只要应用自己的依赖
npx playwright@1.66.1 install webkit   # 第一次用时装 WebKit
npm run spec:visual                          # 全部重新生成，约 10 分钟
npm run spec:visual -- --only ledger         # 只重做文件名含 ledger 的状态（或某一段的段名）
npm run spec:visual -- --no-components       # 不重做组件
npm run spec:visual -- --index-only          # 只重写这一页（改了 readme-text.md 之后）
```

- Playwright 不在 `package.json` 里，`npm run spec:visual` 通过 `npx -p playwright@1.66.1` 临时取用，`npm ci` 不变重。版本写死，WebKit 跟着版本走。
- 脚本自己起一个开发服务器（`vite`，假数据模式，端口 5317，可用 `SPEC_PORT` 换），用完关掉。不连任何线上站点。
- **可复现**的做法：Playwright 的时钟固定在上面那一刻；「路上」「回来后」用 `tp:mock-trip-day` 固定到行程的某一天；每个状态一个新的浏览器上下文（假数据在页面内存里，重新打开就回到示例之旅的初始状态）；关掉动画、过渡和光标；懒加载的图改成立即加载，等字体、图片解码和页面不再变化后再量。
- PNG 用 `pngsqueeze.mjs` 无损重压（逐行选滤波、去掉全不透明的透明通道、最高压缩级别），像素不变。装了 `oxipng` 也可以再压一遍。
- 页面状态的清单在 `states.mjs`，组件的清单在 `components.mjs`。加一页：在 `states.mjs` 里加一条（路由、要设的 localStorage、要点的按钮、几句交互说明），重新生成。

复现程度见文末「复现验证」。

## 每一段有哪些页面状态

### 地基：登录、我的旅书、开一本、书内导航（`foundation/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 登录（我的旅书，未登录） | 默认 | [login--default.md](foundation/login--default.md) | [png](foundation/login--default.png) | [标注](foundation/login--default.annotated.png) | 9 |
| 我的旅书 | 默认 | [home--default.md](foundation/home--default.md) | [png](foundation/home--default.png) | [标注](foundation/home--default.annotated.png) | 15 |
| 我的旅书 | 空 | [home--empty.md](foundation/home--empty.md) | [png](foundation/home--empty.png) | [标注](foundation/home--empty.annotated.png) | 9 |
| 我的旅书 | 加载骨架 | [home--loading.md](foundation/home--loading.md) | [png](foundation/home--loading.png) | [标注](foundation/home--loading.annotated.png) | 6 |
| 我的旅书 | 出错 | [home--error.md](foundation/home--error.md) | [png](foundation/home--error.png) | [标注](foundation/home--error.annotated.png) | 12 |
| 开一本 | 默认 | [new-book--default.md](foundation/new-book--default.md) | [png](foundation/new-book--default.png) | [标注](foundation/new-book--default.annotated.png) | 31 |
| 开一本 | 表单出错 | [new-book--invalid.md](foundation/new-book--invalid.md) | [png](foundation/new-book--invalid.png) | [标注](foundation/new-book--invalid.annotated.png) | 34 |
| 开一本 | 展开「更多」并加了一位同行人 | [new-book--more.md](foundation/new-book--more.md) | [png](foundation/new-book--more.png) | [标注](foundation/new-book--more.annotated.png) | 33 |
| 开一本 | 开好之后 | [new-book--created.md](foundation/new-book--created.md) | [png](foundation/new-book--created.png) | [标注](foundation/new-book--created.annotated.png) | 22 |
| 找不到这一页 | 默认 | [not-found--default.md](foundation/not-found--default.md) | [png](foundation/not-found--default.png) | [标注](foundation/not-found--default.annotated.png) | 5 |

### 今天与行程（只读）（`reading/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 今天 | 出发前 | [today--before.md](reading/today--before.md) | [png](reading/today--before.png) | [标注](reading/today--before.annotated.png) | 54 |
| 今天 | 出发前，有封面 | [today--before-cover.md](reading/today--before-cover.md) | [png](reading/today--before-cover.png) | [标注](reading/today--before-cover.annotated.png) | 60 |
| 今天 | 路上（第 2 天 16:00） | [today--on-the-road.md](reading/today--on-the-road.md) | [png](reading/today--on-the-road.png) | [标注](reading/today--on-the-road.annotated.png) | 60 |
| 今天 | 回来后 | [today--back.md](reading/today--back.md) | [png](reading/today--back.png) | [标注](reading/today--back.annotated.png) | 31 |
| 今天 | 有人退出之后（departures 场景，路上） | [today--departures.md](reading/today--departures.md) | [png](reading/today--departures.png) | [标注](reading/today--departures.annotated.png) | 60 |
| 今天 | 加载骨架 | [today--loading.md](reading/today--loading.md) | [png](reading/today--loading.png) | [标注](reading/today--loading.annotated.png) | 15 |
| 今天 | 出错 | [today--error.md](reading/today--error.md) | [png](reading/today--error.png) | [标注](reading/today--error.annotated.png) | 7 |
| 今天 | 邀请面板 | [today--invite-sheet.md](reading/today--invite-sheet.md) | [png](reading/today--invite-sheet.png) | [标注](reading/today--invite-sheet.annotated.png) | 8 |
| 行程 | 第 1 天 | [itinerary--day1.md](reading/itinerary--day1.md) | [png](reading/itinerary--day1.png) | [标注](reading/itinerary--day1.annotated.png) | 44 |
| 行程 | 第 4 天（有待定项） | [itinerary--day4-candidates.md](reading/itinerary--day4-candidates.md) | [png](reading/itinerary--day4-candidates.png) | [标注](reading/itinerary--day4-candidates.annotated.png) | 36 |
| 行程 | 「这一天还缺什么」展开 | [itinerary--gaps-open.md](reading/itinerary--gaps-open.md) | [png](reading/itinerary--gaps-open.png) | [标注](reading/itinerary--gaps-open.annotated.png) | 50 |
| 行程 | 空（新开的书） | [itinerary--empty.md](reading/itinerary--empty.md) | [png](reading/itinerary--empty.png) | [标注](reading/itinerary--empty.annotated.png) | 29 |
| 行程 | 加载骨架 | [itinerary--loading.md](reading/itinerary--loading.md) | [png](reading/itinerary--loading.png) | [标注](reading/itinerary--loading.annotated.png) | 13 |
| 日程详情 | 住宿（入住河畔旅舍） | [item--stay.md](reading/item--stay.md) | [png](reading/item--stay.png) | [标注](reading/item--stay.annotated.png) | 58 |
| 日程详情 | 交通（雾川 → 星原 特急） | [item--transport.md](reading/item--transport.md) | [png](reading/item--transport.png) | [标注](reading/item--transport.annotated.png) | 51 |
| 日程详情 | 活动（雾川博物馆） | [item--activity.md](reading/item--activity.md) | [png](reading/item--activity.png) | [标注](reading/item--activity.annotated.png) | 39 |
| 日程详情 | 待定：并排比较备选 | [item--candidates-undecided.md](reading/item--candidates-undecided.md) | [png](reading/item--candidates-undecided.png) | [标注](reading/item--candidates-undecided.annotated.png) | 33 |
| 日程详情 | 已定下（雾川拉面） | [item--candidates-chosen.md](reading/item--candidates-chosen.md) | [png](reading/item--candidates-chosen.png) | [标注](reading/item--candidates-chosen.annotated.png) | 27 |
| 这一天怎么走 | 第 1 天 | [route--day1.md](reading/route--day1.md) | [png](reading/route--day1.png) | [标注](reading/route--day1.annotated.png) | 53 |
| 这一天怎么走 | 第 3 天（有长途票） | [route--day3.md](reading/route--day3.md) | [png](reading/route--day3.png) | [标注](reading/route--day3.annotated.png) | 60 |
| 预订清单 | 默认 | [bookings--default.md](reading/bookings--default.md) | [png](reading/bookings--default.png) | [标注](reading/bookings--default.annotated.png) | 20 |
| 预订清单 | 版本冲突 | [bookings--conflict.md](reading/bookings--conflict.md) | [png](reading/bookings--conflict.png) | [标注](reading/bookings--conflict.annotated.png) | 50 |

### 账本（`ledger/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 账本 | 默认（余额、每个人、怎么结清、汇率、预算、明细） | [ledger--default.md](ledger/ledger--default.md) | [png](ledger/ledger--default.png) | [标注](ledger/ledger--default.annotated.png) | 60 |
| 账本 | 首屏 | [ledger--first-screen.md](ledger/ledger--first-screen.md) | [png](ledger/ledger--first-screen.png) | [标注](ledger/ledger--first-screen.annotated.png) | 60 |
| 账本 | 记一笔面板 | [ledger--add-expense.md](ledger/ledger--add-expense.md) | [png](ledger/ledger--add-expense.png) | [标注](ledger/ledger--add-expense.annotated.png) | 28 |
| 账本 | 明细只看退税 | [ledger--filter-tax.md](ledger/ledger--filter-tax.md) | [png](ledger/ledger--filter-tax.png) | [标注](ledger/ledger--filter-tax.annotated.png) | 14 |
| 账本 | 路上（悬浮记一笔） | [ledger--on-the-road.md](ledger/ledger--on-the-road.md) | [png](ledger/ledger--on-the-road.png) | [标注](ledger/ledger--on-the-road.annotated.png) | 60 |
| 账本 | 有人退出之后 | [ledger--departures.md](ledger/ledger--departures.md) | [png](ledger/ledger--departures.png) | [标注](ledger/ledger--departures.annotated.png) | 60 |
| 账本 | 加载骨架 | [ledger--loading.md](ledger/ledger--loading.md) | [png](ledger/ledger--loading.png) | [标注](ledger/ledger--loading.annotated.png) | 15 |
| 账本 | 空（新开的书） | [ledger--empty.md](ledger/ledger--empty.md) | [png](ledger/ledger--empty.png) | [标注](ledger/ledger--empty.annotated.png) | 47 |
| 退税 | 默认 | [tax-refunds--default.md](ledger/tax-refunds--default.md) | [png](ledger/tax-refunds--default.png) | [标注](ledger/tax-refunds--default.annotated.png) | 60 |
| 退税 | 回程那天的提醒 | [tax-refunds--before-flight.md](ledger/tax-refunds--before-flight.md) | [png](ledger/tax-refunds--before-flight.png) | [标注](ledger/tax-refunds--before-flight.annotated.png) | 60 |

### 图册（`album/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 图册 | 按天 | [album--by-day.md](album/album--by-day.md) | [png](album/album--by-day.png) | [标注](album/album--by-day.annotated.png) | 39 |
| 图册 | 按景点 | [album--by-place.md](album/album--by-place.md) | [png](album/album--by-place.png) | [标注](album/album--by-place.annotated.png) | 60 |
| 图册 | 只看第 1 天 | [album--one-day.md](album/album--one-day.md) | [png](album/album--one-day.png) | [标注](album/album--one-day.annotated.png) | 40 |
| 图册 | 大图 | [album--viewer.md](album/album--viewer.md) | [png](album/album--viewer.png) | [标注](album/album--viewer.annotated.png) | 13 |
| 图册 | 大图：没有预览的格式 | [album--viewer-no-preview.md](album/album--viewer-no-preview.md) | [png](album/album--viewer-no-preview.png) | [标注](album/album--viewer-no-preview.annotated.png) | 14 |
| 图册 | 改归属面板 | [album--move-sheet.md](album/album--move-sheet.md) | [png](album/album--move-sheet.png) | [标注](album/album--move-sheet.annotated.png) | 20 |
| 图册 | 多选 | [album--select.md](album/album--select.md) | [png](album/album--select.png) | [标注](album/album--select.annotated.png) | 49 |
| 图册 | 上传队列 | [album--upload-queue.md](album/album--upload-queue.md) | [png](album/album--upload-queue.png) | [标注](album/album--upload-queue.annotated.png) | 48 |
| 图册 | 空（新开的书） | [album--empty.md](album/album--empty.md) | [png](album/album--empty.png) | [标注](album/album--empty.annotated.png) | 19 |
| 图册 | 加载骨架 | [album--loading.md](album/album--loading.md) | [png](album/album--loading.png) | [标注](album/album--loading.annotated.png) | 18 |

### 手动编辑（`editing/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 编辑日程 | 编辑面板（住宿） | [item-editor--stay.md](editing/item-editor--stay.md) | [png](editing/item-editor--stay.png) | [标注](editing/item-editor--stay.annotated.png) | 60 |
| 编辑日程 | 加一项 | [item-editor--new.md](editing/item-editor--new.md) | [png](editing/item-editor--new.png) | [标注](editing/item-editor--new.annotated.png) | 39 |
| 改这一天 | 面板 | [day-editor--default.md](editing/day-editor--default.md) | [png](editing/day-editor--default.png) | [标注](editing/day-editor--default.annotated.png) | 12 |
| 改这一段 | 面板 | [leg-editor--default.md](editing/leg-editor--default.md) | [png](editing/leg-editor--default.png) | [标注](editing/leg-editor--default.annotated.png) | 23 |
| 行程 | 保存之后的撤回提示 | [itinerary--saved-toast.md](editing/itinerary--saved-toast.md) | [png](editing/itinerary--saved-toast.png) | [标注](editing/itinerary--saved-toast.annotated.png) | 60 |
| 预订 | 编辑面板 | [booking-editor--default.md](editing/booking-editor--default.md) | [png](editing/booking-editor--default.png) | [标注](editing/booking-editor--default.annotated.png) | 25 |
| 待整理 | 默认 | [inbox--default.md](editing/inbox--default.md) | [png](editing/inbox--default.png) | [标注](editing/inbox--default.annotated.png) | 18 |
| 待整理 | 点开一张 | [inbox--open.md](editing/inbox--open.md) | [png](editing/inbox--open.png) | [标注](editing/inbox--open.annotated.png) | 11 |
| 今天 | 加封面面板 | [cover-sheet--default.md](editing/cover-sheet--default.md) | [png](editing/cover-sheet--default.png) | [标注](editing/cover-sheet--default.annotated.png) | 16 |

### 动态、历史、AI、设置（`activity-history-ai/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 动态 | 默认（含等确认的 AI 改动） | [activity--default.md](activity-history-ai/activity--default.md) | [png](activity-history-ai/activity--default.png) | [标注](activity-history-ai/activity--default.annotated.png) | 45 |
| 动态 | 展开一组 | [activity--group-open.md](activity-history-ai/activity--group-open.md) | [png](activity-history-ai/activity--group-open.png) | [标注](activity-history-ai/activity--group-open.annotated.png) | 49 |
| 历史 | 默认（和定稿相比） | [history--default.md](activity-history-ai/history--default.md) | [png](activity-history-ai/history--default.png) | [标注](activity-history-ai/history--default.annotated.png) | 60 |
| 历史 | 选一版和现在比 | [history--compare-version.md](activity-history-ai/history--compare-version.md) | [png](activity-history-ai/history--compare-version.png) | [标注](activity-history-ai/history--compare-version.annotated.png) | 53 |
| 历史 | 存一版 | [history--save-sheet.md](activity-history-ai/history--save-sheet.md) | [png](activity-history-ai/history--save-sheet.png) | [标注](activity-history-ai/history--save-sheet.annotated.png) | 14 |
| 连接 AI | 默认 | [connect-ai--default.md](activity-history-ai/connect-ai--default.md) | [png](activity-history-ai/connect-ai--default.png) | [标注](activity-history-ai/connect-ai--default.annotated.png) | 43 |
| 连接 AI | 改范围面板 | [connect-ai--scope-sheet.md](activity-history-ai/connect-ai--scope-sheet.md) | [png](activity-history-ai/connect-ai--scope-sheet.png) | [标注](activity-history-ai/connect-ai--scope-sheet.annotated.png) | 17 |
| 这本书的设置 | 默认 | [settings--default.md](activity-history-ai/settings--default.md) | [png](activity-history-ai/settings--default.png) | [标注](activity-history-ai/settings--default.annotated.png) | 44 |
| 今天 | 书已归档 | [settings--archived-today.md](activity-history-ai/settings--archived-today.md) | [png](activity-history-ai/settings--archived-today.png) | [标注](activity-history-ai/settings--archived-today.annotated.png) | 52 |
| 行程 | 书已归档 | [settings--archived-day.md](activity-history-ai/settings--archived-day.md) | [png](activity-history-ai/settings--archived-day.png) | [标注](activity-history-ai/settings--archived-day.annotated.png) | 34 |
| 邀请 | 没登录 | [join--logged-out.md](activity-history-ai/join--logged-out.md) | [png](activity-history-ai/join--logged-out.png) | [标注](activity-history-ai/join--logged-out.annotated.png) | 14 |
| 邀请 | 已经在书里 | [join--member.md](activity-history-ai/join--member.md) | [png](activity-history-ai/join--member.png) | [标注](activity-history-ai/join--member.annotated.png) | 10 |
| 认领名字 | 默认 | [claim--default.md](activity-history-ai/claim--default.md) | [png](activity-history-ai/claim--default.png) | [标注](activity-history-ai/claim--default.annotated.png) | 18 |

### 旅书（`book/`）

| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |
|---|---|---|---|---|---|
| 旅书 | 阅读页 | [reader--default.md](book/reader--default.md) | [png](book/reader--default.png) | [标注](book/reader--default.annotated.png) | 60 |
| 旅书 | 首屏 | [reader--first-screen.md](book/reader--first-screen.md) | [png](book/reader--first-screen.png) | [标注](book/reader--first-screen.annotated.png) | 60 |
| 旅书 | 导出面板 | [reader--export-sheet.md](book/reader--export-sheet.md) | [png](book/reader--export-sheet.png) | [标注](book/reader--export-sheet.annotated.png) | 9 |
| 旅书 | 出错 | [reader--error.md](book/reader--error.md) | [png](book/reader--error.png) | [标注](book/reader--error.annotated.png) | 7 |
| 自由页面 | 默认 | [book-pages--default.md](book/book-pages--default.md) | [png](book/book-pages--default.png) | [标注](book/book-pages--default.annotated.png) | 14 |
| 手记 | 默认 | [journal--default.md](book/journal--default.md) | [png](book/journal--default.png) | [标注](book/journal--default.annotated.png) | 20 |
| 只读链接 | 默认 | [share-settings--default.md](book/share-settings--default.md) | [png](book/share-settings--default.png) | [标注](book/share-settings--default.annotated.png) | 43 |


## 组件

每个组件一份，量出它的每个变体（尺寸、内边距、字、颜色、圆角、可点区域），配小截图。变体取自真实页面，链接写在每个变体下面。

| 组件 | 规格 | 变体 |
|---|---|---|
| 底部导航 | [components/bottom-nav.md](components/bottom-nav.md) | 整条；选中的标签；未选中的标签 |
| 页头 | [components/page-header.md](components/page-header.md) | 带返回和操作（预订清单）；带小字和操作（图册）；今天的页头（书名、头像、设置、邀请）；小节标题带旁注 |
| 卡片 | [components/card.md](components/card.md) | 默认（内边距 16）；列表卡片（行自带内边距）；列表卡片的一行；要处理的提醒卡片 |
| 状态标签 | [components/status-tag.md](components/status-tag.md) | 要处理 attention（待订）；办完了 done（已订）；修改 accent；新增 done；删除 removed；中性 neutral（定稿于）；待定（时间线里） |
| 按钮 | [components/button.md](components/button.md) | 主要 primary（墨底）；主要 primary（按钮，开一本）；次要 secondary；强调描边 accent-outline；胶囊 pill（页头操作）；文字链接按钮 link；禁用 disabled（认领页，没选时） |
| 日期条 | [components/date-strip.md](components/date-strip.md) | 整条；选中；未选中 |
| 时间线的一条 | [components/timeline-row.md](components/timeline-row.md) | 带备注；带状态标签（已订）；时段（上午）；待定项；紧凑（今天页） |
| 路段 | [components/leg-connector.md](components/leg-connector.md) | 只有方式和时长（这一天怎么走，第一段）；带备注和「看这一段」 |
| 金额 | [components/money.md](components/money.md) | 余额里的大号金额；应收（每个人）；应付（每个人）；明细里的原币和折算 |
| 同行人头像 | [components/member-avatar.md](components/member-avatar.md) | 叠放的一组（今天页头）；单个（已登录）；单个（未认领，半透明）；列表里（账本·每个人） |
| 开关 | [components/switch.md](components/switch.md) | 关；开（点一下之后）；禁用（只读连接） |
| 输入框 | [components/input.md](components/input.md) | 默认（带标签）；聚焦；出错（带说明）；日期；选择框 |
| 选项（Choice） | [components/choice.md](components/choice.md) | 记一笔面板里的一组；选中；未选中 |
| 底部面板 | [components/bottom-sheet.md](components/bottom-sheet.md) | 记一笔；编辑日程 |
| 配图 | [components/figure.md](components/figure.md) | 日程详情的配图（可横滑，带来源）；行程页这一天的配图 |
| 空状态 | [components/empty-state.md](components/empty-state.md) | 带两个入口（新书的一天）；只有一句话（回收站） |
| 对比的一行 | [components/diff-row.md](components/diff-row.md) | 修改；新增；删除（动态里） |
| 撤回提示 | [components/undo-toast.md](components/undo-toast.md) | 已保存 · 撤回 |
| 归档横幅 | [components/banner.md](components/banner.md) | 归档 |
| 版本冲突 | [components/conflict-notice.md](components/conflict-notice.md) | 预订清单里 |
| 出错 | [components/error-state.md](components/error-state.md) | 我的旅书 |
| 加载骨架 | [components/skeleton.md](components/skeleton.md) | 今天 |
| 分段切换与筛选胶囊 | [components/segmented.md](components/segmented.md) | 分段切换；筛选胶囊（选中）；筛选胶囊（未选中） |
| 记一笔 · 拍一张（路上悬浮） | [components/on-the-road.md](components/on-the-road.md) | 账本页上 |

## 没覆盖到的

| 页面 / 状态 | 为什么没有 |
|---|---|
| 只读分享页 `/s/:token` | 原生不做（设计文档 §4：用系统浏览器打开网页） |
| `/b/:bookId/items/:itemId` | 只是跳转，没有自己的界面：读出日程在哪一天后换成日程详情 |
| 离线：底部「离线 · N 笔待同步」、明细里的「待同步」、「这一页还没存到手机里」 | 开发模式的假数据由 Service Worker 应答，断网也照样返回；要看这些状态得用 `build:mock` + `preview:mock` 并断网，本脚本没做。行为见 frontend/README「Offline」 |
| 日程、路段、手记的版本冲突 | 假数据只在「星原手作工坊」的认领上制造一次冲突（已截：`reading/bookings--conflict`）；冲突的样子各处共用 `ConflictNotice`，见组件 `conflict-notice` |
| 待整理、动态、自由页面为空 | 假数据没有对应的场景（`empty` 场景只清空书的列表）。空状态的样子见组件 `empty-state`；动态的回收站为空已在 `activity--default` 里 |
| 图册上传队列「正在上传 N%」的进度 | 假数据瞬间传完，截到的是「已传好」；进度行与它同一种样式，文案见 `src/copy/album.ts` 的 `queue.status` |
| 上传失败的各种原因（图册满了、太大、不是照片、限流） | 假数据不会返回这些错误。文案在 `src/copy/album.ts` 的 `queue.error`、`queue.wait`，样式与队列里的一行相同 |
| 我的旅书里「发不出去的账」 | 要先有离线时记下、之后又不能再打开的书里的账，开发模式造不出来 |
| 大图里的「存到手机」进度和分享面板、凭证 PDF | 依赖下载和系统分享面板；原生用系统组件（设计文档 §7） |
| 日程详情里配图的全屏查看 | 与图册的大图同一种样式，见 `album--viewer` |
| 设置里的二次确认（改名、移出、删除这本书、退出这本书） | 只截了设置页本身和归档后的结果；确认都是同一种底部面板，见组件 `bottom-sheet` |
| 电脑上的两栏布局 | 原生只做 iPhone 竖屏 |
| 「有新版本 · 刷新」、下拉刷新、页面转场 | 网页特有，原生用系统行为（见「给原生实现的提示」） |

## 网页版自身的不一致

只列实测到的（数字来自本目录的表和 `.json`）。原生实现时先按「建议」做，并在 PR 里说明；要统一的话应由 PM 改 ui.md 和网页。

| #   | 现象                                                     | 实测                                                                                                                                                                                                           | 在哪                                                                                      | 建议                                                               |
| --- | -------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| 1   | 最常用的字号 14px 不是令牌                               | 14/21 出现 500 多次：所有按钮、列表行标题、今天页的说明句、时间线（紧凑）的标题                                                                                                                                | 几乎每页                                                                                  | 原生加一个「控件字 14/21」，按钮和行标题用它；不要套成正文 15      |
| 2   | 16px 的强调字不是令牌                                    | 16/21 半粗、16/24 半粗，共约 50 处                                                                                                                                                                             | 今天页头的书名「示例之旅」、「改了 6 处，其中 5 处经 AI」、我的旅书的书名、自由页面的页名 | 照 16 做，记成偏差                                                 |
| 3   | 页头左上的返回链接字号和位置不一                         | 一般页面 14/21 中、y=16；今天页的「我的旅书」12/17 中、y=4；日程详情的「返回这一天」y=8                                                                                                                        | `today--*`、`item--*` 与其他页                                                            | 原生用系统导航栏的返回，不照搬；今天页的「我的旅书」用系统返回样式 |
| 4   | 卡片内边距不全是 16                                      | 16（多数）；12：认领页的选项、退税的每一笔、备选卡片；上下 14、左右 16：今天页「待整理」卡片和「和你有关」的每一行；16/16/6/16：今天页「和定稿相比」（底部被 44 高的链接撑满）                                 | 见括号里的页面                                                                            | 卡片照 16；列表型卡片的行照表里的数（行自带内边距）                |
| 5   | 小节标题不统一                                           | 标准是小节标题 17/24 粗；日程详情里「地点」「住宿」「预订」「凭证」「备注」是 15/21 半粗；只读链接页的「一直包含」「永远不会出现」15/21 粗；自由页面的页名 16/21 半粗；备选区的「从 2 个备选里定下」12/17 半粗 | `item--*`、`share-settings--default`、`book-pages--default`、`item--candidates-chosen`    | 日程详情的块标题按 15 半粗做（它们是同一页里的一组）；其余按表     |
| 6   | 页面标题到下面第一块内容的距离不一                       | 12（行程）、16（我的旅书、图册、开一本、自由页面）、20（账本）、24（这本书的设置）、28（预订清单）                                                                                                             | 各页 `h1` 之后的第一行                                                                    | 照每页的表；若要统一，取 16                                        |
| 7   | 图册的加载骨架没有小字「示例之旅」，标题比加载完低 19    | 骨架里标题 y=16，加载完 y=35                                                                                                                                                                                   | `album--loading` 对 `album--by-day`                                                       | 原生的骨架照加载完的版式画（README 要求「数据到了不跳」）          |
| 8   | 非令牌的圆角                                             | 日期条的每一天 12；骨架块 8；大图的「关闭」4                                                                                                                                                                   | `itinerary--*`、各 `*--loading`、`album--viewer`                                          | 照数字做                                                           |
| 9   | 旅书阅读页的按钮行高 25.2（继承了阅读排版的 1.8 倍行高） | 其他页的按钮是 14/21                                                                                                                                                                                           | `reader--*` 的「分享」「导出」「打印」「管理页面」                                        | 按钮一律 14/21；高度仍是 44，看不出差别                            |
| 10  | 历史里「恢复」按钮行高 19（字号 14）                     | 其他按钮 21                                                                                                                                                                                                    | `history--*`                                                                              | 同上                                                               |
| 11  | 出错时今天页和旅书页没有页头                             | 「没能加载出来」卡片直接在顶上（今天 y=32、旅书 y=24），没有返回和书名；我的旅书出错时页头还在（卡片 y=83）                                                                                                    | `today--error`、`reader--error`、`home--error`                                            | 原生保留导航栏和标题，只把内容换成出错卡片                         |

## 给原生实现的提示

**照搬的：**

- 间距：页边距 20、卡片内边距 16、卡片之间 12、标题到卡片 12（实测全站一致）、列表行的内边距和行间距（看表）。
- 字号层级：大字 36/42 粗（今天的倒计时）、页面标题 24/32 粗、小节标题 17/24 粗、正文 15/21、次要 13/19、标签 12/17、导航 11/14，加上实际在用的 14/21（见不一致 #1）。字重照表（400/500/600/700）。
- 圆角：卡片 14、按钮和输入框 10、标签 6、胶囊 22；头像和开关全圆。
- 颜色：一律用令牌名取值。状态标签五种颜色、应收蓝应付橙、琥珀只表示「要处理」、绿只表示「办完了」。
- 最小可点区域 44。表的备注里标了网页上低于 44 的（多是行内的小链接和时间线里的紧凑行），原生应把点击区扩到 44，外观不变。
- 重复元素的间距（时间线、照片格子 1–2 像素的缝、列表行之间 0 加分隔线）。

**不该照搬的：**

- 底部导航：网页的高度是 6 + 48 + 10（`max(10px, 安全区)`），含 Safari 和主屏幕 App 的安全区处理。原生用系统 `TabView`，高度和安全区交给系统；只照搬选中蓝色粗体、未选中墨 2 的配色。
- 页头的「返回」链接、网页的页面转场、换天的横滑动画、`view-transition`：原生用系统导航栏、返回手势和转场。
- 底部面板：网页的面板是自己画的（圆角、遮罩、标题栏）；原生用 `.sheet` 和高度档位，只照搬里面的内容排版。
- 字体度量：网页在这台机器上用的是 SF 和苹方（没有装 Inter），和 iOS 系统字体同一套，但 WebKit 和 SwiftUI 的行高算法略有不同，同一段文字可能差 1–2 像素。行高按令牌写死（`lineSpacing` 或固定行高），不要逐像素对齐截图。
- 整页截图里的吸底元素：截图时把吸底的导航放回了滚到底的位置，悬浮的「记一笔 · 拍一张」放在了页底。真实的 App 里它们一直在屏幕底部。
- 「开发模式登录」卡片、开发用的场景开关：只在网页开发模式出现。
- 封面的三层模糊：用系统材质近似，不必复刻 CSS 的 `backdrop-filter` 叠法。

## 复现验证

在同一台机器（macOS、Playwright 1.66.1 的 WebKit）上连续完整生成两次，两次的全部文件（截图、标注图、规格表、`.json`、组件、这一页）**逐字节相同**。

做到这一点靠的是：固定时钟和时区、每个状态一个新的上下文、关掉动画、等页面稳定后再量、PNG 重压是确定的。换一台机器、换 macOS 或 WebKit 的版本后，字体渲染会让截图的像素有差别，表里的数字可能差 0.5 像素以内的小数（字宽）；版式数字（间距、圆角、颜色、字号）不会变。所以截图的差异要看图，不要逐字节比。

还抽查了 11 个状态的 16 行（今天、行程、账本、图册、日程详情、历史、连接 AI、预订清单、设置、旅书阅读页），在新开的页面里用 `getBoundingClientRect` / `getComputedStyle` 单独重量，位置、尺寸、字号、字重、圆角都和表里一致。
