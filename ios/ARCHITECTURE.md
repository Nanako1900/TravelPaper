# iOS 的写法

新加一页之前读这一篇。规则来源：[设计文档](../docs/design/2026-12-21-ios-app.md)、[ui.md](../docs/design/ui.md)、[任务书](../docs/prompts/ios/02-build-all.md)。

## 每一页的样子

一页 = 一个 `@Observable` 的仓库对象（读数据、写数据）+ 一个或几个 SwiftUI 视图。照网页对应的页面做：网页的 `pages/<页>/` 和 `features/<功能>/` 是行为的标准答案，`docs/design/reference/<段>/<页>--<状态>.md` 是尺寸的标准答案。

### 读数据：`Resource<T>` + `ResourceView`

```swift
@MainActor @Observable
final class DayStore {
    let day: Resource<Components.Schemas.DayDetail>
    init(bookID: String, date: String, env: AppEnvironment) {
        let api = env.api
        day = Resource(key: .book(bookID, "day", date), cache: env.cache) { () async throws(APIError) -> Components.Schemas.DayDetail in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getDay(path: .init(bookId: bookID, date: date)).ok.body.json }
        }
    }
}
```

- `Resource` 先拿离线副本（如果 `CachePolicy` 允许存这个键），再取新的；取不到时保留旧的并记下 `savedAt`。
- 视图里：`StaleNote(resource:)` 放在内容最上面（显示「没连上网络 · 显示的是…的内容」）；`ResourceView(resource:) { 骨架 } content: { value in … }` 处理加载、出错（带重试）、没有权限（回到我的旅书）。**空**和**归档**由页面按内容判断（ui.md §7 的六种状态）。
- 缓存键照网页的 React Query 键（`frontend/src/api/keys.ts`）写成 `CacheKey`，白名单在 `Store/CachePolicy.swift`（照 `app/localCache/policy.ts`）。新的键要先在白名单里加，并在 `LocalCacheTests.policyIsAnAllowList` 里加一行。
- 页面出现时 `.task { await store.x.load() }`；下拉刷新 `.refreshable`。

### 写数据

- 一律 `api.call { … }`，抛出的都是 `APIError`。
- 写请求：`headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(version), idempotencyKey: APIClient.idempotencyKey())`（按契约里这个操作要哪几个头）。`X-TP-CSRF` 的真值由鉴权层填。
- 写完用服务端返回的新值 `resource.set(...)`，或者重新 `load()`。
- 错误给人看：`ErrorText.text(for: error, offline: !env.network.isOnline)`。`version_conflict` 用 `ConflictNotice`（`error.current(as: Booking.self)` 解出服务端的当前版本）。**不显示服务端的英文 message。**
- 能撤回的写入成功后 `env.toasts.show(文案) { 撤回 }`；撤回整组用 `ChangeSets.revert(响应头 X-Change-Set 的值, …)`，它返回撤回之后该说的话。例子：`Features/Today/TodayStore.swift` 的 `run`。
- 生成的代码会把请求头的值百分号编码，`HeaderValueMiddleware` 把契约里的几个头还原；新加的原样头要加进它的清单。

### 书里的东西

- 书里的页面把内容包在 `BookGate { overview in … }` 里：书的概览没读到时是骨架、读不到是出错和重试、显示旧内容时页顶有说明。
- 登录过期（任何请求 401）由 `SessionStore.expired()` 统一回到登录页，页面不用管。
- `BookStore`（`Features/BookShell/BookShell.swift`）：这本书的概览 `GET /books/{id}`（书、同行人、每天摘要、计数），书里每一页都能 `@Environment(BookStore.self)` 拿到。`store.book`、`store.members`、`store.moneyBook`、`store.archived`、`store.today(now:)`（目的地的今天和阶段）。
- 归档的书：`BookShell` 顶上已经有横条；页面里把写入口藏起来（`store.archived`）。
- 标签的第一页在 `BookShell.swift` 末尾的 `TodayTab` / `ItineraryTab` / `LedgerTab` / `AlbumTab` / `BookReaderTab`，各段把它们换成真正的页面（放到 `Features/<段>/` 里，`BookShell.swift` 只留一行）。
- 推入的页面：在 `BookDestination` 里加一个 case，`router.push(BookDestination.x(...))` 或 `NavigationLink(value:)`。跨标签跳转：`router.open(book:tab:)` 换标签后 `router.push(_, in:)`。
- 书里页面之间的链接（网页 `routes.*`）：`router.follow(BookLink.x)`（`Features/Today/BookLinks.swift`）。还没做的页面在那里推入占位页；做好一页就把它的 case 换成真正的去处，所有入口一起生效。
- 行程的数据在 `BookStore.itinerary`（`ItineraryStore`：每一天、缺口、预订、图册计数、附件，以及定下和撤回备选），行程标签和推入的详情共用。行程正在看哪一天是 `router.itineraryDate`；`BookLink.day` / `.item` / `.itemByID` 换到行程标签再换天、推入详情（网页 `/days/…` 在行程标签下）。
- 编辑的入口（加一项、改这一天、编辑、加配图、拍一张、传照片、记这一项的花费）现在都是 `BookLink` 里的占位去处，第 3–5 段做好面板后在 `follow` 里接上。
- 契约类型的短名字（`Item`、`Booking`、`DayDetail`…）在 `API/SchemaAliases.swift`，新的也加在那里，免得两段重名。
- 弹出的面板：系统 `.sheet`，内容用 `SheetContainer`；高度 `.presentationDetents`。
- 看大图：`.fullScreenCover(item:)` 里放 `PhotoViewer`（左右滑、双指和双击放大，读屏有放大缩小动作）。页面里的配图左右滑（`Figure`）是自己排一行图、按手指横移，不用嵌套的横向滚动视图或 `TabView` 的分页：放在导航栏下的竖向滚动里，它们会按安全区挪动每一页。
- 详情一类的页面：`DetailSection`（标题 15 半粗 + 内容）、`FactList`（中性底的标签和值，号码可复制）、`CopyButton`，在 `Features/Itinerary/DetailParts.swift`。没有内容的块整块不画。

### 时间、金额、名字

- 「现在」一律 `env.clock.now()`（界面测试固定在 2026-12-01 10:00 东京）。目的地的今天：`DateText.today(in: book.timezone, now:)`。日期字符串都是 `YYYY-MM-DD`，按目的地时区理解，`DateText` 里的函数照网页 `lib/time.ts`。
- 金额是整数最小单位 + 币种，`MoneyFormat` / `MoneyText` 照网页 `lib/money.ts`。**余额和结算以服务端为准，不在 App 里算。**
- 名字校验 `Names`（照 `lib/names.ts`）。

### 文案

- 全部来自 `Copy.*`（`Resources/Copy.generated.swift`，从网页 `frontend/src/copy/*.ts` 导出）。键名 = 网页的「导出名.路径」，函数文案在 Swift 里也是函数。
- 网页里带判断的文案函数没导出（清单在 `Copy.generated.swift` 末尾的 `CopyNotExported`），在 Swift 里用导出的其他文案拼出同样的判断。
- **注意**：参数在结果里都出现的带判断函数会被导出，但只有其中一个分支（例如 `today.countdown(0)` 会说「还有 0 天出发」，网页是「今天出发」）。用到文案函数之前先看网页源码；其他分支写进 `copy-ios.json`，照网页的判断拼（例子：`Features/Today/TodayCopy.swift`）。
- 只在 App 里用的文案写进 `Resources/copy-ios.json`（键名用 `ios.` 开头），再跑 `node Tools/Copy/export-copy.mjs`。
- 按服务端给的键找文案、可能没有的：`LIfPresent("…")`，不要用 `Copy.x[key]`（找不到会在调试版断言）。

### 视觉

- 颜色 `Color.tp(.ink2)` / `.foregroundStyle(.tp(.ink3))`；字 `.tpFont(.body, .semibold, digits: true)`；间距 `TPSpace`；圆角 `TPRadius`；动画 `.tpAnimation(...)`（自动照顾「减弱动态效果」）。不写十六进制，不写系统字号。
- 组件在 `Components/`（ui.md §6），调试版「组件总览」里都有。没有的先照 `docs/design/reference/components/` 加进 `Components/`。
- 标签的第一页用页面里自己的标题 `PageTitle(eyebrow:title:) { 右上的一个操作 }`，隐藏系统导航栏；推入的页面用系统导航栏。

### 无障碍

- 能点的东西至少 44×44，有中文的 `accessibilityLabel`；组合起来读的卡片用 `.accessibilityElement(children: .combine)`。
- 字号都随动态字体（`tpFont` 已经处理）；布局在最大字号下不截断要换行。文字旁边有按钮的行用 `AdaptiveStack`（辅助功能字号时改成竖排）。
- 界面测试要找的元素加 `accessibilityIdentifier("段.元素")`。

## 测试

- 单元测试（Swift Testing，`TravelPaperTests/`）：仓库对象和纯函数。假的接口用 `FakeTransport`（`APITests.swift`），按 operationId 放准备好的响应；`makeAPI(transport)` 得到 `APIClient`。离线缓存用 `LocalCache.make(inMemory: true)`。
- 界面测试（XCUITest，`TravelPaperUITests/`）：继承 `TPUITestCase`。`try await launch(.init(scenario: "default", tripDay: "1 16:00", cover: "busy"))` 先把假后端恢复成网页规格截图的那个状态，再启动 App；`snap("<段>", "<页>--<状态>")` 截图存进 `Screenshots/<段>/`。场景和设置照 `frontend/scripts/visual-spec/states.mjs` 里同名的状态。`TP_OPEN_BOOK` 可以直接进到示例之旅（id 见假后端 `/api/v1/books`）。
- 跑：`scripts/build.sh test -only-testing:TravelPaperTests`；界面测试先起假后端 `node Tools/MockServer/server.mjs`。全部：`scripts/ci.sh`。
- 并排对照：`swift scripts/side-by-side.swift <段> <输出目录>`。

## 不做的

推送、小组件、iPad 专门布局、Apple Watch；设计文档 §2 之外的依赖；连线上站点。
