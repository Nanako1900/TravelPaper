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

- `Resource` 先拿离线副本（如果 `CachePolicy` 允许存这个键），再取新的；取不到时保留旧的并记下 `savedAt`。正在读时又 `load()`（写完之后重读，而页面的读还在路上）：不另发，等这一次读完再读一次才返回，写之后的重读不会被跳过。读在自己的任务里，页面的 `.task` 被取消不会把读到一半的变成「没有网络」。
- 视图里：`StaleNote(resource:)` 放在内容最上面（显示「没连上网络 · 显示的是…的内容」）；`ResourceView(resource:) { 骨架 } content: { value in … }` 处理加载、出错（带重试）、没有权限（回到我的旅书）。书里的一部分（某一天）用 `ResourceView(resource:, scope: .part)`：不存在只说读不到（日期改了），没有权限才回到我的旅书——回到我的旅书时会删掉这本书存下的凭证。**空**和**归档**由页面按内容判断（ui.md §7 的六种状态）。
- 缓存键照网页的 React Query 键（`frontend/src/api/keys.ts`）写成 `CacheKey`，白名单在 `Store/CachePolicy.swift`（照 `app/localCache/policy.ts`）。新的键要先在白名单里加，并在 `LocalCacheTests.policyIsAnAllowList` 里加一行。
- 页面出现时 `.task { await store.x.load() }`；**挂在一直画着的东西上**：`Group` 或自定义视图里只有一个不成立的 `if` 时什么也没画，`.task`、`.onAppear` 不运行（`EmptyHostTests`）；下拉刷新 `.pageRefresh { … }`（不直接用 `.refreshable`，见下面「回到前台和现在」）。
- 同一个接口在书里只建一个 `Resource`：预订清单在 `BookStore.bookings.list`（今天、行程、详情、这一天怎么走、预订清单共用），某一天在 `BookStore.itinerary.day(date)`。新的仓库对象要用它们时在 init 里传进去，不要自己再建一个同键的（两个对象各自在内存里，写完一个另一个不变）。

### 回到前台和「现在」（`App/Foreground.swift`、`AppClock`）

- `RootView` 把 `scenePhase` 交给 `Foreground`。只有进过后台才算离开（控制中心、来电横幅、App 里的选照片面板不算）；离开至少 30 秒，或者已经 5 分钟没有因为回来重读过，`refreshes` 加一。
- `.pageRefresh { … }` 同时是下拉刷新和回来时的重读，只有正在看的那一页做。重读只换内容，不动滚动位置和正在填的字。回来时要少读一些、或者有「再看更多」的列表（账本、图册、待整理）用 `pageRefresh(onReturn:_:)`，分页用 `PagedReload` 重读到原来那么多，不缩回第一页。
- 「现在」只从 `env.clock.now()` 拿，并且在视图的 `body` 里拿：`AppClock` 是可观察的，App 开着时每到整分钟走一下，回来时马上走一下，读过它的视图自己重画，不问服务端。存进 `@State` 的不会跟着走。
- 界面测试的时钟固定不走。另有 `TP_CLOCK_RUNS=1`（从固定的时刻开始走）、`TP_NOW_ON_RETURN`（回来换成这一刻）、`TP_FOREGROUND_SECONDS`（代替 30 秒）。

### 离线

- **读过的**：只要走 `Resource`、键在 `CachePolicy` 白名单里，就自动存在手机上（SwiftData，按人归属，七天）。重开 App 没网时 `SessionStore` 用存下的账号，`Resource.load()` 先拿出副本、取新的失败时留着它并记下 `savedAt`；页面顶上的 `StaleNote` 说「没连上网络 · 显示的是…的内容」。不在白名单的（缺口提示、邀请、附件描述、单独读一项）离线时就是出错或不显示，和网页一样。
- **凭证**（`Store/Vouchers.swift`，照网页 features/vouchers）：只存 `role: voucher` 的附件。文件放在 Application Support/Vouchers（不进 iCloud 备份），一张一个文件夹（`thumb`、`content.<pdf|png|jpg>`），旁边 `index.json` 记着是谁的（`owner` = 登录的人）、哪本书、多大、什么时候存的、服务端的描述。规则：预览都存，文件本身不超过 8 MB 且总共不超过 60 MB（放不下时最久没更新的书让位）；换了人整个删掉；退出、登录过期（`SessionStore.clearLocal`）全部删掉；书打不开了（`AppRouter.leaveBook` → `onLostBook`）删掉那本书的；不在任何预订和看过的日程项上的删掉。
  - 什么时候存：进一本书时在线读到新的预订清单后（`BookStore.keepVouchers`，预订清单上的和手机上存着的每一天里各项的）；凭证的方块读到描述时（`VoucherGrid`）；打开一张时（`VoucherPage`）。
  - 怎么用：附件的描述 `ItineraryStore.attachment(id)` 的 `Resource` 带 `local:`，没网时从 `Vouchers` 拿（也带 `savedAt`）；图片 `ImageLoader` 先找手机上存着的文件；打开用系统的 QuickLook（`VoucherPage`），显示「已存到手机」，离线时再加 `FreshnessNote`。方块上「已存到手机」：`env.vouchers.saved(owner:)`。
  - 只替索引现在的主人存：主人由登录时的 `SessionStore` 用 `indexFor(owner:)` 认定；`keepOne`、`keepContent` 不认主人，主人不对（已经退出、换了人）就什么也不存，进书时的 `keep` 每等一次网络都再看一次主人。这样一次还在路上的下载不会在退出之后把上一个人的凭证写回手机。
  - 太大不存的凭证打开时写到 `Vouchers.viewOnce`（临时目录里的一个文件夹，不进备份，退出、换人时和存下的一起删掉）。
  - 凭据只在请求头里，文件按附件的标识存，地址和日志里都没有凭据。
- **记的账（发件箱）**（`Store/Outbox.swift`、`OutboxStore.swift`、`OutboxSync.swift`，照网页 features/outbox）：
  - 记一笔一律 `env.outbox.createOrQueue(bookID:body:receipt:)`：**先写进 `OutboxStore`，再带固定的幂等键发**；收下了、或者拒收（4xx，照常抛出，面板里说）就从手机上删掉。结果是 `.created(_, changeSetID:, key:)`、`.queued(key)`（没网、没回答、5xx、429、401，或 8 秒没回答：留着用同一个键发）、`.notKept(unsure:)`（手机上没存成，也没记上或不确定）或 `.ownerChanged`（什么也不说）。只有记一笔这样，别的写入没网就是出错（「这一步需要联网」）。
  - 直接发的那次有结果之前，键在 `outbox.inFlight` 里：发件箱不同时再发，也不能丢掉（`isSending(key)` 包括它和发件箱在发的）。面板说了「待同步」之后才到的拒收标成「没记上」。撤回用 `withdraw(key)`，已经到了的返回改动组。
  - 有小票时 `.created` 之后必须接着调 `uploadReceipt(key:)`，传完才把这一笔交还给发件箱；没传上的小票留着由发件箱接着传，键是 `<账的键>-r`（改动组关上了单独传，用 `-r2`）。
  - 读不出不等于空：读不出时不写、不清理，之后 `reread()`；逐条解码，坏的原样另存到 `broken/`，账本「还没同步」里说一声。磁盘格式没变。
  - 发之前和回来后都核对是谁的（`outbox.owner()`）。没等到回答的转账记在 `outbox.transferTries`：重试用同一个键，失败后先重读，读到已经变了就不发。**同一个键照回第一次的回答，哪怕那一笔后来撤回了**：用旧键发的，回来以后核对（转账 `record`，记一笔 `Outbox.create(plan:)`）：点之前列表里就有它的、或者现在不在了的，都不是这一次的，换新的键再记。发件箱自己再发的例外：记上过又不在了的不加回去，转成 `check` 问人。改这里先看 `AgainTable` 那张表。发件箱的每个请求也都带着 `SendAs.stillMe`。转账还带着 `SendAs.stillMe`：鉴权层拿到凭据以后再问一次是不是点它的那个人，换了人就不发出去。
  - 存在 Application Support/Outbox（`index.json` + 每张小票一个文件，不进 iCloud 备份，文件保护到第一次解锁）。每一笔记着 `owner`（记的人）和 `bookID`。只有服务端收下、或者人丢掉才删：换了人、登录过期、App 升级都留着（别人的不显示、不发，登录页说一句「这台手机上有没同步的账」）；退出登录前提醒有几笔，确认「仍然退出」才删他自己的（`discardOwner`）；界面测试 `TP_RESET=1` 全部清空。书打不开了也留着，我的旅书「发不出去的账」里一笔一笔丢。
  - 发：`env.outbox.run(force:)`，一次一轮、旧的在前、一笔一笔发，每一次都是同样的请求体和键；没回答就停下（后面的也会失败），按 5 秒、10 秒…最多 5 分钟再来；拒收的标成「没记上」并记下原因，接着发下一笔；401 全部停下等登录；一次发出可能在 23 小时前就到了的不自己重发（「请核对」）。账记上后小票（≤ 10 MB 才存）用 `<键>-r` 传进那笔账的改动组。什么时候跑：登录（`RootView` 看 `session.account?.id`，force）、系统网络回来（`NetworkState.systemOffline` 变 false，force）、回到前台、账本出现、刚放进去一笔、「现在同步」、到了下一次该发的时候。
  - 看：`env.outbox.mine(in: bookID)`（账本的「还没同步」和余额下的估算，`PendingExpenses.swift`）、`mine(outside:)`（我的旅书）、`count(owner:)`、`othersWaiting`、`sending`。收下一笔后 `outbox.synced[bookID]` 加一，`BookShell` 看到它变就重新读整本账。
  - 估算：`LedgerMath.pendingNetChange`（照 estimate.ts，128 位整数精确换算、按加入次序分），只用来写「算上它们估计…，同步后以账本为准」。余额和结算仍然只用服务端的。
- 动态和历史：改动列表的第一页、等确认的组、各版存着（网页 policy.ts 一样）；回收站、对比、一组的全部操作不存（没网时出错，写着「这一步需要联网」）。撤回、生效、恢复、存一版都要网。
- 图册：照片的列表（每种筛选的第一页）和计数存着（离线能看墙，图片本身不存，格子是中性底）；我没传完的、我删掉的不存。测试 `AlbumOfflineTests`。
- 测试：单元测试 `OfflineTests`（一个在线的环境读一遍存进同一个缓存，再用 `FakeTransport.failWith = URLError(.notConnectedToInternet)` 的环境新建仓库对象，断言值还在、`showsStale`、错误是 network）；界面测试 `RouteBookingsUITests.testOfflineRelaunchShowsWhatWasSeen`（第一次 `TP_IN_MEMORY_STORE=0` 用磁盘上的存储；重开时 `TP_SERVER_URL` 换成没人听的端口、`TP_RESET=0`）。
- 发件箱的测试：单元测试 `OutboxSyncTests`（照 sync.test.ts，假的服务端）、`OutboxLiveTests`（真的接口客户端 + `FakeTransport.failWith`：没网连记三笔、网络回来三笔按次序各发一次、重试用原来的键、拒收、401、换人、退出）；界面测试 `ExpenseUITests.testThreeRecordedOfflineArriveOnceEachInOrder`（第一次在线存到磁盘，重开连没人听的端口记三笔，再重开连假后端，直接问假后端三笔各一次、次序、余额）。

### 写数据

- 一律 `api.call { … }`，抛出的都是 `APIError`。
- 写请求：`headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(version), idempotencyKey: APIClient.idempotencyKey())`（按契约里这个操作要哪几个头）。`X-TP-CSRF` 的真值由鉴权层填。
- 写完用服务端返回的新值 `resource.set(...)`，或者重新 `load()`。`set` 之后，正在路上的那次读作废并再读一次，用回答直接换掉值的 store 不用自己处理晚到的旧答案。
- 错误给人看：`ErrorText.text(for: error, offline: !env.network.isOnline)`。`version_conflict` 用 `ConflictNotice`（`error.current(as: Booking.self)` 解出服务端的当前版本）。**不显示服务端的英文 message。**
- 能撤回的写入成功后 `env.toasts.show(文案) { 撤回 }`；撤回整组用 `ChangeSets.revert(响应头 X-Change-Set 的值, …)`，它返回撤回之后该说的话。例子：`Features/Today/TodayStore.swift` 的 `run`。
- 带凭据下载文件（原图、压缩包）：`api.download(...)`（见「图册」）；只要一个带凭据的 `URLRequest`：`api.urlRequest(for:query:)`（凭据只在请求头里，只发给协议、主机、端口都和配置一样的地址）。
- 生成的代码会把请求头的值百分号编码，`HeaderValueMiddleware` 把契约里的几个头还原；新加的原样头要加进它的清单。

### 书里的东西

- 书里的页面把内容包在 `BookGate { overview in … }` 里：书的概览没读到时是骨架、读不到是出错和重试、显示旧内容时页顶有说明。
- 登录过期（任何请求 401）由 `SessionStore.expired()` 统一回到登录页，页面不用管。带的是现在的令牌才退出登录（`AuthProvider.isCurrent`），换了令牌之后才回来的旧请求当作没连上：生成的客户端在 `AuthMiddleware` 里判断，下载和上传用 `api.rejected(request)`。
- `BookStore`（`Features/BookShell/BookShell.swift`）：这本书的概览 `GET /books/{id}`（书、同行人、每天摘要、计数），书里每一页都能 `@Environment(BookStore.self)` 拿到。`store.book`、`store.members`、`store.moneyBook`、`store.archived`、`store.today(now:)`（目的地的今天和阶段）。
- 归档的书：`BookShell` 顶上已经有横条；页面里把写入口藏起来（`store.archived`）。
- 标签的第一页在 `BookShell.swift` 末尾的 `TodayTab` / `ItineraryTab` / `LedgerTab` / `AlbumTab` / `BookReaderTab`，各段把它们换成真正的页面（放到 `Features/<段>/` 里，`BookShell.swift` 只留一行）。
- 推入的页面：在 `BookDestination` 里加一个 case，`router.push(BookDestination.x(...))` 或 `NavigationLink(value:)`。跨标签跳转：`router.open(book:tab:)` 换标签后 `router.push(_, in:)`。
- 书里页面之间的链接（网页 `routes.*`）：`router.follow(BookLink.x)`（`Features/Today/BookLinks.swift`）。每个 case 在那里接到真正的去处，所有入口一起生效。
- 行程的数据在 `BookStore.itinerary`（`ItineraryStore`：每一天、缺口、预订、图册计数、附件，以及定下和撤回备选），行程标签和推入的详情共用。行程正在看哪一天是 `router.itineraryDate`；`BookLink.day` / `.item` / `.itemByID` 换到行程标签再换天、推入详情（网页 `/days/…` 在行程标签下）。
- 编辑的入口：加一项、改这一条、改这一天、这一段怎么走、封面（`router.edit`，见下面「手动编辑」）；待整理 `BookDestination.inbox`。「这一天的照片」「这里的照片」「传照片」已经接到图册（见下面「图册」）。
- 账本的数据在 `BookStore.ledger`（`LedgerStore`，`Features/Ledger/`）：余额、结算、汇率、预算、退税、全部明细、全部同行人（含退出的，`ledger.named(overview.members)` 合起来起名字），明细按筛选分页 `ledger.pages(LedgerFilters)`。今天页传 `ledger:` 进 `TodayStore`，读同一份。写入在 `LedgerWrites.swift`：`transfer(rowKey, .mark/.confirm/.cancel, env:)`、`setRate`、`refundStep`，冲突在 `transferConflict` / `refundConflict` 上，返回 `.saved / .conflict / .failed / .busy`；写完 `reload()` 整本账。
- 记一笔：任何地方 `bookStore.ledger.presentAddExpense(ExpensePrefill(...))`（日程项用 `ExpensePrefill(item:)`，退税 `.init(taxRefund: true)`），点一笔账 `presentEdit(expense)`，「还没同步」里的「改一改」`presentQueued(item)`；`BookShell` 用 `.sheet(item: ledger.expenseSheet)` 打开 `ExpenseSheet`（`Features/Ledger/ExpenseSheet*.swift`、`ExpenseQuickFields`、`ExpenseMoreFields`、`ReceiptPicker`）。表单的值、校验、变成契约的字段、改一笔的补丁在 `ExpenseForm`（照网页 expenseForm.ts，纯函数，有单元测试）；面板的状态和动作在 `ExpenseSheetModel`；写入在 `ExpenseWrites.swift`（`createExpense` 经过发件箱、`editExpense`、`deleteExpense`、`uploadReceipt`、`fetchExpense`）。
- 合并补丁（PATCH）要写 `null` 清掉字段时：生成的请求体类型写不出 null，把拼好的 JSON（`JSONValue.data(patch)`）放进 `MergePatchBodyMiddleware.$body.withValue(...)` 再调接口，这一层换掉 PATCH 的请求体（例子：`LedgerStore.editExpense`）。
- 上传文件（multipart）：生成的代码给文件那一部分写 `text/plain`，服务端按这一部分的类型收；文件部分用 `.undocumented(MultipartRawPart(name: "file", filename:, headerFields: [Content-Type], body:))` 自己拼（例子：`Outbox.upload`、`AttachmentAPI.upload`）。`MultipartLikeBrowserMiddleware` 把每一部分的头写成浏览器 `FormData` 的样子（`name` 在前，JSON 部分带 `filename="blob"`）。
- 退税能退多少一律用 `RefundEstimates`（`refund_summary` 的两个口径，不自己加），「没算进来」的共同账笔数用 `LedgerLogic.unconverted`；两个数不能混用。
- 退税清单：`BookDestination.taxRefunds`，`router.follow(.taxRefunds)` 换到账本标签再推入。
- 选择框（网页 `<select>`）：`TPSelect(label:options:selection:identifier:)`，系统菜单，样子照网页的选择框。单选的胶囊：`ChoiceChip(…, radio: true)`。行内的小链接放大可点范围：`.expandedTapTarget()`。分享文件：`ShareSheet(items:)`。
- 契约类型的短名字（`Item`、`Booking`、`DayDetail`…）在 `API/SchemaAliases.swift`，新的也加在那里，免得两段重名。
- 弹出的面板：系统 `.sheet`，内容用 `SheetContainer`；高度 `.presentationDetents`。`SheetContainer` 里也挂着撤回提示（内容底部、按钮上面），面板里写入后的提示不会被面板盖住。从一个面板里打开另一个面板（标为已订 → 记一笔、待同步的一笔 → 改一改）：先收起这一个，等约 0.45 秒再设下一个。
- 看大图：`.fullScreenCover(item:)` 里放 `PhotoViewer`（左右滑、双指和双击放大，读屏有放大缩小动作）。图册的大图另有 `AlbumViewer`（信息和操作），放大的那一层共用 `ZoomableImage`。页面里的配图左右滑（`Figure`）是自己排一行图、按手指横移，不用嵌套的横向滚动视图或 `TabView` 的分页：放在导航栏下的竖向滚动里，它们会按安全区挪动每一页。
- 详情一类的页面：`DetailSection`（标题 15 半粗 + 内容）、`FactList`（中性底的标签和值，号码可复制）、`CopyButton`，在 `Features/Itinerary/DetailParts.swift`。没有内容的块整块不画。
- 预订的写入一律 `BookStore.bookings.run(booking, .claim / .unclaim / .markBooked(body), env:, overview:)`，返回 `.saved / .conflict / .failed / .busy`；冲突在 `bookings.conflict` 上，页面在那一行画 `ConflictNotice`，「用对方的」`useTheirs()`，「还是…」`useMine`。「刚操作过的行留在原位」是各页自己的状态，只在那一页开着时算（和网页一样）：预订清单写之前 `BookingsLogic.pin(_:me:in:)` 钉进页面的 `@State`；今天页点过的行 `TodayStore.touch(_:)`。
- 地图链接（Google Maps URLs）一律 `Support/Maps.swift`（照网页 lib/maps.ts，值都编码）；「导航」用 `Maps.navigateURL(place)`（人贴的链接优先，服务端按名字生成的不算）；日程详情的「在地图中打开」仍只用这一项自己的 `maps_url`（假设 25）。
- 凭证的方块 `VoucherGrid`（`Features/Vouchers/`），点开 `router.follow(.voucher(id))`；同一项的几张一起看 `.vouchers(ids)`。
- 路上的今天页只照 `TodayPlan` 画（`Features/Today/TodayPlan.swift`，纯值：我参加的、下一站、要出示的、今晚住）。悬浮的「拍一张」「记一笔」挂在导航栈外面，安全区传不进它里面的页面：书里新加的页面走 `bookDestinations()` 就自带 `onTheRoadRoom()`，底部空出按钮的高度。

### 图册（`Features/Album/`，第 4 段）

- 数据在 `BookStore.album`（`AlbumStore`）：计数 `summary` 就是 `BookStore.itinerary.album`（行程上的「这一天的照片 6 张」同一份）；照片按筛选分页 `album.pages(AlbumFilter)`（第一页走 `Resource`，键 `.albumPhotos(book, filter.keyPart)`，存手机；后面的在内存里，滚到底 `loadMore()`）；我没传完的 `pending`、我删掉的 `deleted`（`.albumMine`，不存）。
- 范围（哪一天、哪个景点、未归类、按天还是按景点）是 `AlbumScope`（网页的地址）：图册标签看 `router.albumScope`；从日程项「这里的照片」推入 `BookDestination.album(scope)`（只看那个景点，系统返回回到那一项）。`router.follow(.album(date:itemID:upload:))`：有项推入，只有日期换到图册标签看那一天；`upload` 设 `router.albumWantsUpload`，图册页看到就 `presentPicker`。
- 分组、块、名字、文件大小、文件名都是纯函数（`AlbumLogic`、`AlbumNames`、`ContentDisposition`，有单元测试）。照片墙是一串块（一天的标题、景点的标题、三列 `LazyVGrid`），放在页面的 `LazyVStack` 里（选择条是它的置顶小节头）；**不要给一串块（`ForEach`）加 padding**，会加在每一块上，用一个空的 `Color.clear.frame(height:)`。
- 小图：`AlbumThumb` → `env.images.thumbnail(path, maxPixel:)`（ImageIO 按格子大小乘屏幕倍数缩，内存按像素计成本、上限约 150 MB），来了淡入。大图：`AlbumViewer`（`.fullScreenCover`，横向 `LazyHStack` + `.scrollTargetBehavior(.paging)` + `.scrollPosition(id:)`，每张是 `ZoomableImage(maxPixel:onZoom:)`，放大时 `.scrollDisabled`）。大图里的改归属面板、交给「文件」的面板、撤回提示（`.toastHost()`）都挂在大图自己身上（页面上的面板在全屏盖住时打不开）。
- 写入：`album.move / delete / restore`（批量，每次最多 200 张，照片带各自的版本，只带 X-TP-CSRF），删除的撤回是恢复服务端返回的那几条；冲突一句话并重新读。改归属到未归类要写两个 `null`：`RawJSONBodyMiddleware.$override`（按操作名换 POST 的请求体，和 `MergePatchBodyMiddleware` 一个办法）。放弃没传完的登记 `album.giveUp`（`DELETE`，If-Match）。
- 能写东西的面板用 `.turnSheet(item:closed:)`（`Components/TurnSheet.swift`），不用 `.sheet(item:)`：右上的 ✕ 在存的途中也能关掉面板，晚到的回答用 `SheetTurn.close()` 收起，已经不是自己那一次就不动；面板里的错误用 `turn.tell`，关掉了改成提示。整本书一份的冲突和错误（`ItineraryEdits`、`InboxStore`）另记 `turn`，对不上就不放上去。
- 放进阅读页：`BookStore.putInReader(photo, at: AlbumPlace, version:)`（`ReaderPhoto.swift`，契约 `useAlbumPhoto`，If-Match 是那一天或那一项的版本）。没等到回答的那一次记在 `album.readerPhotoTry`，再点用同一个版本和幂等键，得到回答后先核对它还在不在。确认前说的几行是纯函数 `ReaderPhoto.notes`；面板 `ReaderPhotoSheet`（`AlbumSheet.reader`）挂在大图上。写完除了 `refreshAfterAttachments()` 还要 `reader.reload()`：阅读页半分钟内不整本重读，新的配图要补。
- 下载：`api.download(path, query:, fallbackName:, progress:)`（`API/FileDownload.swift`）用系统的下载任务写到 `tmp/Downloads/<随机>/<Content-Disposition 的名字>`，不进内存；非 2xx 读成 `APIError`，401 回登录。原图、压缩包（`album.original`、`album.zip`）交给「文件」：`.exportsFile($file, toasts:)`（`UIDocumentPickerViewController(forExporting:asCopy: false)`，挪过去不复制，大的压缩包不占两份），面板收起就删临时文件夹。
- 存到手机：`album.saveToPhotos` → `AlbumSaver`（先要「仅添加」权限，下载原图，原样交给 `PhotoLibraryWriter`，用完删掉）。真的是 `SystemPhotoLibrary`（`PHAssetCreationRequest` 加一个 `.photo` 资源，原文件名、格式照 mime）；测试换成假的，核对交给它的文件的 SHA-256 等于服务端给的字节。
- **选照片和上传**（`Features/Album/Upload/`，设计文档 §7）：
  - 入口 `album.presentPicker(.library / .camera, to: AlbumPlace)` 设 `pickerRequest`，`AlbumPage` 用 `.sheet(item:)` 打开 `AlbumPickerSheet`：`AlbumPhotoPicker`（`PHPickerViewController`，`.current` 不转码）或 `AlbumCamera`。选好的 `PickedImport.load` 在 `loadFileRepresentation` 的回调里把原文件复制进 `UploadStore`，再 `album.add(files, to:)`。调试版 `TP_PICKER_SAMPLES` 跳过选择器，把画出来的图交给同一个 `add`（界面测试的参考图）。
  - 队列 `UploadQueue`（`env.uploads`，整个 App 一个，照网页 uploadQueue.ts）：`add`、`retry`、`remove`（停传输、取消登记）、`clearFinished`、`wake`（读不出的清单再读，接着传）、`pause(except:)`（登录过期、换人：停下，原件和进度留着）、`discardOwner`（确认退出登录，只有这里和用户自己放弃时删原件）。只跑 `owner()`（登录的账号）的，每一步再核对一次。对外做的事全在 `UploadDeps` 里（`UploadDeps.live` 是真的），测试换成假的；出错怎么办在 `UploadErrors.classify`。`AlbumStore.uploads` / `leftOver` 是这本书里我的；`queue.listen(book:)` 传好一张时叫 `album.photosChanged()`。
  - 存：`UploadStore`（建在下面「待传队列」的 `QueueStore` 上；Application Support/Uploads：`index.json` + `files/<文件夹>/<原名>`、`files/<键>/preview.jpg`，不进备份，文件保护到第一次解锁，锁屏时系统还要读）。存的是整条 `UploadItem`（登记、走到哪一步、摘要），传完的不存。
  - 传字节：`api.putFile(path, file:, contentType:, tag:, transfer:)` → `FileTransfer`。真的是 `BackgroundTransfer`（后台 URLSession，`uploadTask(with:fromFile:)`，代理回调在主线程的队列上，`MainActor.assumeIsolated` 进来；传输的名字 `<键>.content` / `.preview` 写在 `taskDescription`；同名的还在跑就等它，传完没人取的结果留着给重开后的队列）。`AppDelegate`（`@UIApplicationDelegateAdaptor`）把系统的 `handleEventsForBackgroundURLSession` 回调存进 `BackgroundSessionEvents`，会话处理完事件时调用。测试用 `FakeTransfer`（`UploadTests.swift`），单元测试的环境默认 `ForegroundTransfer`。
  - 界面：`UploadQueueList` / `UploadQueueRow` 放在 `AlbumUploadPanel` 的说明下面、「上次没传完」上面；话在 `UploadText`（照网页 uploadText.ts）。

### 待传队列（图册和附件，`Store/QueueStore.swift`）

- `QueueStore<Entry>`：`index.json` + `files/`，不进备份，文件保护到第一次解锁；`UploadStore` 和 `AttachmentStore` 共用，图册清单的格式没有变。`load()` 返回 nil 是「清单在但读不出来」，这时 `save` 不写、`sweep` 不清；认不得的条目另存成 `broken-*.json`。
- `AttachmentQueue`（`env.attachments`，整个 App 一个）：拍的、选的先把原件和清单写到手机上再传，离开那一页、那本书照样传。幂等键、改动组、第一次发出的时刻在发出之前存下，重开后原样再用；超过 23 小时没等到回答的停在 `check` 由人决定。没回答、服务器忙按 5、15、30、60、120 秒自己再试；目标 404 可以 `moveToInbox`。空间不够时字节留在内存里照样传，界面照实说。`AttachmentUploads` 只是一处（待整理、一项日程……）看队列的窗口，加上那一处传不了的和没取出来的张数。传好一份时 `AppEnvironment.attachmentDone` 出提示、叫那一处重新读。
- 两个队列的唤醒都走 `AppEnvironment.wakeUploads()`：登录、换人、网络回来、回到前台、手机解锁（`protectedDataDidBecomeAvailable`）。它先停下别人的（还不知道谁登录时不停），再接着传自己的。
- 删原件只在：传好、跳过、不能重试的失败、本人放弃、确认退出登录（`AppEnvironment.signOut`，提醒里的数来自 `unsent(of:)`，照片和账一起说）。书打不开了的在「我的旅书」列出来（`UnreachableUploads`），可以先存到别处。
- 测试：`PhotoSafetyTests`、`UploadTests`、`UploadQueueTests`。假后端的 `uploadsDown`（`/__mock/reset`）和 `POST /__mock/uploads` 让界面测试模仿传不上去。

### 登录、解锁、时间往回调

- `AuthProvider.isCurrent(_:)` 收一个发出过的请求的请求头，开发登录比 cookie，正式登录比 `Authorization`。
- `AppEnvironment.unlocked()`：第一次解锁后要再读的都放在这里。`LocalCache.reopen()`、`Vouchers.reread()` 在 `SessionStore.refresh()` 开头也会叫。
- 发出时刻和下一次时刻只用 `OutboxSync.mayBeForgotten` 和 `isDue` 判断，不直接比时间。
- 直接在页面上改、不开面板的一格用 `HeldEdit`；分页列表收回第一页时 `resets` 加一，晚到的页不接。

### 手动编辑（`Features/Editing/`，第 5 段）

- 入口一律 `router.follow(.newItem(date:) / .editItem(date:id:) / .editDay / .editLeg(date:from:to:))`，它设 `router.edit`（`EditRequest`），`BookShell` 在各个标签之上用系统面板打开 `EditSheet`（和记一笔一样）。收起：`router.edit = nil`。归档的书不画入口。
- 表单是纯函数（有单元测试）：`ItemForm`（网页 itemForm.ts：值、`validate` 一次说出全部问题、`fields` 变成契约字段、`diff` 只发改了的字段的合并补丁、`applying` 先画出来的样子、`clock` 整理手打的钟点）、`Moves`（moves.ts：上移下移、拖放、挪到另一天、按服务端的 `sort` 放进一天）、`LegForm`、`DayForm`。补丁和请求体都是 `[String: JSONValue]`（能写 null）。
- 写入在 `BookStore.edits`（`ItineraryEdits` + `ItemWrites.swift`、`DayLegWrites.swift`），面板收起后撤回提示还要能撤回。每个写入返回 `.done / .conflict / .failed`：`.done` 面板收起；`.conflict` 时 `itemConflict` / `dayConflict` / `legConflict` 上是服务端现在的版本，面板顶上 `ConflictNotice`，「用对方的」`useTheirs…()` 返回对方的版本给面板重填表单，「还是用我的」`useMine…(env:)` 带对方的版本再发我的（日程项是 `ItemEditorModel.keepMine`）；`.failed` 时原因在 `edits.error`（面板底部，填的不丢）。`busy` 是在做什么（按钮转圈、都不能点）。
- 先画出来再发：改一项、同一天里挪、改这一天、改或删一段路先改 `itinerary.day(date)`（和概览里这一天的摘要），不成就放回原来的；加一项、删一项等服务端回答。成功后 `done(...)` 出撤回提示（`ChangeSets.revert` 整组撤回，再重读那几天），`refresh(dates)` 重读概览、那几天、预订清单、缺口。
- 请求体：PATCH 用 `MergePatchBodyMiddleware.$body`，POST 新的一项和 PUT 路段用 `RawJSONBodyMiddleware.$override`（操作名 `createItem` / `upsertLeg`），生成的请求体只占位。头照契约：改、删、挪带 If-Match（看到的版本；这一天从没改过是 "0"），加一项、挪带 Idempotency-Key，都带 X-TP-CSRF；路段已经有的带 If-Match 和 `leg_id`。
- 面板打开时记下看到的那一项（`base`），保存时和它比、带它的版本：面板开着时别人改了就是冲突，不会悄悄盖掉。面板里上移、下移成功后 `base` 换成挪过之后的（版本变了）。在面板里换主图、删主图后 `base` 只在面板管的字段没被别人改过时换成新的（`ItemForm.sameFormFields`）。冲突出现时 `SheetContainer(revealTop:)` 滚回最上面。
- 幂等键：会重试的「加」在面板里留一个键（`@State`，请求体变了才换新的），传给 `edits.add(…, key:)`、`bookings.create(…, key:)`、`AttachmentAPI.addPhoto(…, key:)`；附件的键和改动组存在待传队列里（见上面「待传队列」），重试原样再用。
- 日程项的面板背后是 `ItemEditorModel`（填的东西、校验、保存、用对方的、还是用我的），单元测试和真后端测试也走它。预估花费、链接、住宿、交通在 `ItemDetailValues.swift`。「还是用我的」先用 `ItemForm.merged` 把我改过的合到对方的版本上，再存一次；改没改过是和打开面板以来看到过的每一版（`seen`）比，按会写到服务端的样子比。
- 改入住日是另一个请求（`POST …/move`）：`ItemForm.nextStep` 决定先存哪一步，`ItineraryEdits.save` 最多两步，第二步带第一步的 `X-Change-Set`；每存好一步面板的 `base` 就换成新的。整个过程包在 `SendAs.me` 里：嵌套时外层的人也要还在，换了人第二步不发。
- 改旅行日期被拒（`date_outside_book`）后由 `OutsideTrip` 去找是哪几天，规矩照后端 `books/settings.go` 的 `checkContentDates`；后端那边加了一种内容，这里也要加。
- 冲突说明用 `ConflictText.text(概括, 不同的几栏)`（`ConflictDiff.swift`），列出双方不同的每一栏；表单加了一栏，`ItemForm.differences`、`LegForm.differences`、`BookingsLogic.differences` 里也要加。
- 改地点名时，服务端自动生成的地图链接（只搜旧地点名的那种）当成没填，不存回去（`ItemForm`、`Support/Maps.swift`）。
- 时间线上直接挪：`ReorderRow`（拖到另一条上、长按菜单和读屏动作的上移下移、编辑），日期条的 `onDrop` 收拖过来的一项挪到那一天（`ItemDrag` 的前缀文字）。都走 `edits.move(…, inSheet: false)`：冲突时换上最新的并说一句。
- 面板的样子：`SheetContainer` + 底部 `EditorFooter`（错误一句 + 按钮，`divider`）；多行输入 `NoteField`；多选的胶囊 `ChoiceChip(checkbox: true)`。
- 撤回提示在书里挂在每个标签的导航栈上（标签栏上面），根上的只管书外面的页面（`toastHost(enabled:)`）。提示占一段底部安全区，而 `NavigationStack` 里的页面拿不到外面这一段：新的 `NavigationStack` 里的页面要显示提示时，页面上挂 `.toastRoom()`，提示仍由外面的 `.toastHost()` 画（面板 `SheetContainer` 和大图不用）。
- **预订**：加一项 `AddBookingSheet` → `bookings.create(body, env:, overview:)`（Idempotency-Key，撤回）；「改」`EditBookingSheet(bookingID:pin:)` 在预订清单页自己的 `.sheet` 里，表单 `BookingForm`（`editDefaults` / `editPatch` 只发改了的 / `otherWrites` 按状态给放弃认领、不用了、改回待订、删除），写入还是 `bookings.run(b, .edit(patch) / .drop / .reopen / .delete, quiet: true)`，删除返回 `.removed`。连上的账变了（`expenseId`）时 `bookings.expenseChanged` 重读账本。
- **附件**（`Features/Attachments/`）：`AttachmentsSection(target:ids:readOnly:personal:)` 一块画好（方块、删掉、拍一张 / 选文件、上传列表、冲突），放在预订的「改」面板、凭证面板、编辑面板「改这一条」、改一笔账里。`FilePickers` 是两个按钮（相机或相册、相册或「文件」），交出 `[LocalFile]`；`FileChecks` 照 fileChecks.ts。上传交给 `AttachmentUploads` → 待传队列（一张一张、第一张的改动组给后面的、失败能重试），删 `AttachmentRemoval`；请求都在 `AttachmentAPI`。写完 `bookStore.refreshAfterAttachments()`（概览、预订、读过的那几天、读过的账本和待整理）。
- **配图和封面**（`Features/Photos/`）：`PhotoSlot(target:photoIDs:primaryID:version:alt:isPlace:readOnly:cover:)`（主图和来源、每一张的设为主图和删掉、再加一张），这一天的 `DayPhoto`、编辑面板里的日程项、封面面板 `CoverSheet` 都用它。加一张 `PhotoAddSheet`（`PhotoForm` 照 photoForm.ts：来源三种、校验、`credit`）；设为主图是 PATCH 书 `cover_photo_id` / 这一天 `photo_id` / 日程项 `cover_photo_id`（If-Match）。
- **待整理**（`Features/Inbox/`）：`BookStore.inbox`（`InboxStore`：只有本人的列表，不存手机；上传、归、删、冲突）。`InboxPage` 推入，点开一张 `InboxSheet`：记成一笔账先收起这个面板，`InboxPage` 在面板的 onDismiss 里 `ledger.presentFromAttachment(a) { expense, changeSet in … }`（记好以后归到那笔账上，同一组改动）、归到… `FileTargetSheet`（`InboxTargets` 照 targets.ts）、删掉。今天页的「拍一张」「选文件」也传进 `bookStore.inbox.uploads`。

### 动态和历史（`Features/Activity/`、`Features/History/`，第 6 段 A）

- 入口：`BookLink.activity(held:)` → `BookDestination.activity(held:)`（`ActivityPage`，`held` 时滚到等确认）；`.history` / `.compare(from:)` / `.compareDay(date)` → `BookDestination.history(CompareParams?)`（`HistoryPage`，带条件时滚到对比）。调试版 `TP_OPEN_LINK=activity|history` 启动时直接推入（界面测试用）。
- 状态在 `BookStore.activity`（`ActivityStore`：改动列表第一页 + 再看更早的、等确认的全部、回收站、点开的组的全部操作、每组撤回的结果、生效的结果、不许的组）和 `BookStore.history`（`HistoryStore`：各版、按条件缓存的对比 `compare(from:params:)`、上一次恢复的结果）。两个都有 `refresh`，`BookStore` 设成 `refreshAfterChange()`：概览、预订、读过的那几天和缺口（`itinerary.reloadLoaded()`）、动态（第一页和往后翻过的几页按顺序重读，翻页途中重读过的丢掉），读过的账本、图册、待整理、各版和正在显示的那一次对比。
- 怎么说一处改动是纯函数（有单元测试）：`ChangeDescribe`（网页 describe.ts：谁、实体、字段名、值怎么写、一处和几处怎么说；值是 `ChangeJSON`，从生成的 `OpenAPIValueContainer` 转来）、`HistoryLogic`（snapshotName.ts、compareView.ts：版本的名字、对比的分类、按改动组分、跳过的原因、余额变化、网页拼的几句）。
- 写入：撤回 `ChangeSets.revertOps(id, opIDs:)`（整组不带 `op_ids`），返回每一处的结果和新的改动组（撤回本身能撤回）；生效 / 丢弃 `confirmChangeSet` / `discardChangeSet`（403 记进 `forbidden`，不再给按钮）；回收站 `restoreTrashEntry`；恢复一处 `restoreDifference`（If-Match 是对比里那一处现在的版本，不在了是 "0"；一天按日期），恢复一组（`change_set_id`，不带 If-Match），整版 `restoreSnapshot(scopes)`；存一版 `createSnapshot(name, final)`；设为定稿 `setFinalSnapshot`（自动的版本带上给它起的名字，撤回是把上一份定稿再设回来）。都带 X-TP-CSRF 和 Idempotency-Key，成功后撤回提示，冲突说一句再重读。历史的写入成功后不等整本书重读完（面板马上收起，重读在后台）。
- 一处改动的样子是 `DiffRow`（`Components/Feedback.swift`，网页 ui/DiffRow：种类标签、标题和上下文、字段旧 → 新、谁什么时候、勾选框、说明、恢复按钮），动态和对比都用它。

### 连接 AI、设置、加入（`Features/AI/`、`Features/Settings/`、`Features/Join/`，第 6 段 B）

- 连接 AI（`ConnectAIPage`）：我的旅书的「连接 AI」卡片（`HomeRoute.connectAI`）和书里的 `BookLink.connectAI`（推在当前标签里）。状态在 `AIConnectionsStore`：连接（`["me","ai-connections"]`，读全部页）和我的书（给范围面板）。改「改动先等我确认」和范围都是 `patchAIConnection`（X-TP-CSRF、If-Match），成功后撤回提示（把这次改的那几个字段改回去）；冲突留在卡片上（`ConflictNotice`：用别人的、用我的＝带着现在的版本再发一次）；断开 `deleteAIConnection`（不能撤回）。契约里没有「新建令牌」：连接由 AI 客户端走 OAuth（MCP 地址 + Nanako 的授权页），App 只显示地址和步骤。这些只有本人能做（App 用自己的登录，不开放给 AI）。新书的「下一步」卡片里 `ConnectAILine` 说我的 AI 能不能碰这本。
- 设置（`SettingsPage`，`BookLink.settings`）：书名、同行人（改名、加名字、移出和同意 / 取消、退出）、邀请链接（开关、换新的、复制、系统分享）、归档 / 取消归档、删除（请求、同意、取消）。写入都在 `SettingsStore.run(SettingsWrite, key:done:undoable:)`：`SettingsAPI.send` 按种类带 X-TP-CSRF、If-Match（书或那个名字的版本）、Idempotency-Key（归档、删除、退出、移出、加名字）；成功后撤回提示（`ChangeSets.undoAction`）和 `BookStore.refreshAfterChange()` + 重读同行人（退出、删掉了这本书的不重读：`SettingsStore.endsBook`）；冲突留在那一节（`key`），「用我的」换成现在的版本再发。退出：`router.left(book:marks:)` 清掉这本书在手机上的一切（`LocalCache.removeAll(under: .book(id))`、凭证），回到我的旅书，还能撤回的「已转」（`LeftMarksSection`，`cancelTransfer`）显示一次。删掉了（只剩我一个人）：`router.bookGone()`。我的旅书的「最近删除」能恢复（`cancelBookDeletion` 不带 If-Match）。
- 链接（`DeepLink.parse(url, hosts:)`）：照网页 app/paths.ts 认路径，只认连的服务器和 `TP_ASSOCIATED_DOMAIN`。认领链接 `/join/:token/claim` 从外面来也只到封面（认领那一步可能直接加入，要人点过「加入」）。`RootView` 的 `onOpenURL`、`onContinueUserActivity(NSUserActivityTypeBrowsingWeb)`、调试版 `TP_OPEN_LINK` 都交给 `AppRouter.handle(_:loggedIn:)`；要登录的页面没登录时记在 `pendingLink`，登录后再去；分享页 `/s/…` 交给系统浏览器。
- 加入（`InviteFlow`）：`AppRouter.Place.invite(token, .cover / .claim)`，没登录也显示封面（`RootView` 的登录分支）；「用 Nanako 登录并加入」设 `wantsLogin` 显示登录页（能返回封面），登录后 `router.loggedIn()` 到认领那一步。封面 `getInviteCover`（不存手机；不挂在页面的 `.task` 上，登录状态一变不会被取消），`my_book_id` 有就是已经在书里。认领 `acceptInvite`（带 `member_id` 认领，不带用账号的名字；422 `member_already_claimed` 说一句并重读名单），没有可认领的名字就直接用账号的名字加入。404 是「这个邀请链接用不了了」。

### 旅书（`Features/Reader/`、`Features/BookPages/`、`Features/Share/`，第 7 段）

- 阅读页的数据在 `BookStore.reader`（`ReaderStore`）：概览和各天用已有的 `Resource`（改了行程跟着变），自由页面读 `BookStore.pages.list`（按次序），手记读 `BookStore.journal.day(date)`。和编辑页是同一份，在那边写完这里就是新的，不要另建。
- 标签下的几页另有三个仓库对象：`pages`（`BookPagesStore`）、`journal`（`JournalStore`）、`share`（`ShareStore`）。自己写完（不是撤回）时：页面重新读列表和概览；手记用回答里的一整天换掉那一天；只读链接用回答换掉设置。撤回、动态里的撤回、历史里的恢复走 `refreshAfterChange()`。
- 入口：`router.follow(.pages)`；`router.journalDate = date; router.follow(.journal)`（`BookLink.pages / .journal / .share` 不带关联值）；`router.follow(.share)`。都推在旅书标签里。
- 页面的写入：`BookPagesStore.Write` 描述一次写入，冲突时 `on(theirs)` 换成对方的版本再发。加、挪的幂等键留到这个写入成功或者内容变了为止。能写 `null` 的请求体经 `BookPagesStore.replacing(operationID, data)`（`RawJSONBodyMiddleware`）。
- Markdown：`MarkdownView(source:title:style:ground:)` 用在阅读页、页面编辑的预览、手记；`.opensBookLinks()` 让自己站点的链接在 App 里打开。
- 打印和屏幕用同一批视图，环境值 `readerPrint` 不为 nil 时去掉只在屏幕上有用的链接。
- **没保存的字**：`AppEnvironment.drafts`（`EditorDrafts`），键是「谁、哪本书」，不放在 `BookStore` 上。`JournalStore.drafts`、`BookPagesStore.draft / keep / forget` 读写它。
- `Markdown.repairTableRules` 只在表单出口（`PageForm`、`JournalStore.save`）和预览用，解析器和网页保持逐条一样。
- 打印：`ReaderPrinter.pdf(_:image:)` 画每一块之前才向 `image` 要它那一张图。
- 只读链接就是钥匙：`CacheKey.share` 不在离线白名单里，不写日志，错误信息里也没有它。

### 正式登录（`API/Auth/`，第 8 段）

- `AppSessionAuth`（`AuthProvider`）给请求加 `Authorization`；`AppLogin.run()` 走一次登录，`LoginBrowser` 是可以换掉的登录窗口；`SessionStore.logIn(with:)` 登录完再 `refresh()`，换人的清理和开发登录同一条路。
- 契约没写的东西（地址、参数名、字段名）只在 `AppLoginContract.swift`。
- 重启后第一次解锁之前钥匙串读不到（`Keychain.isLocked` → `AuthProvider.isLocked`）：接口层不发请求，当作没连上，不退出登录。
- 退出时最多等服务端 `SessionStore.logoutWait`（5 秒）。
- `config.appLogin` 和 `config.devLogin` 二选一，`config.canLogIn` 决定放不放登录按钮。开关和上线步骤见 README「正式登录」。

### 契约里还没有的取值（`API/TolerantEnum.swift`）

后端先上线、手机上的 App 还是旧的，这种时候常有。`Tools/APIGen/normalize-openapi` 的规则 8 只对响应用得到的枚举加 `unknownValue`，给有判别字段的 `oneOf` 加兜底分支；`generate-api.sh` 再让这些枚举遵守 `TolerantEnum`（数目对不上就失败）。

- 读：不认识的值读成 `.unknownValue`；`oneOf` 读成 `.UnknownVariant`（留着原来的 JSON，`text("kind")` 取得到）。
- 显示：`L("….\(值)")` 遇到它给「其他」（`ios.unknown.value`）。选项列表用 `knownCases`，不用 `allCases`。
- 存：离线副本的编码器带着 `keepsUnknownValues`，存得下。
- 发：普通的编码器遇到它抛错；手工拼的 PATCH、原样 JSON 由中间件查一遍（`TolerantValue.assertSendable`）。表单比较改动时，没动过的不认识的值不算改动。

### 时间、金额、名字

- 「现在」一律 `env.clock.now()`（界面测试固定在 2026-12-01 10:00 东京；会不会往前走见「回到前台和现在」）。目的地的今天：`DateText.today(in: book.timezone, now:)`。日期字符串都是 `YYYY-MM-DD`，按目的地时区理解，`DateText` 里的函数照网页 `lib/time.ts`。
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
- 文字按钮和行内链接用 `.tapTarget`、`.inlineTapTarget`、`InlineLink`：高度写在按钮里面，写在 `Button` 外面的 `minHeight: 44` 只占地方、点不到。
- 字号都随动态字体（`tpFont` 已经处理）；布局在最大字号下不截断要换行。文字旁边有按钮的行用 `AdaptiveStack`（辅助功能字号时改成竖排）。
- 界面测试要找的元素加 `accessibilityIdentifier("段.元素")`。
- 能长按选中的字用 `selectableText()`（`Components/Buttons.swift`），它带 `selectable` 标识；字里有链接的不用它。有意只露个头的摘要标 `excerpt`。面板 `SheetContainer` 底部按钮那一条的标识是 `sheet.footer`。无障碍检查按这几个标识认人。
- 不认识的取值：编码时拦住是最后一道；表单里要留着原样，补丁里不写。
- `TravelPaperUITests/AccessibilityChecks.swift`：`TextFit`（放不放得下）、`Contrast`（从截图量对比度）、`Covers`（什么盖住了内容），它们自己不启动 App。`TextFit.styles` 和 `Theme/TPFont.swift` 的字号表是两份，改字号时一起改。

## 测试

- 单元测试（Swift Testing，`TravelPaperTests/`）：仓库对象和纯函数。假的接口用 `FakeTransport`（`APITests.swift`），按 operationId 放准备好的响应；`makeAPI(transport)` 得到 `APIClient`。离线缓存用 `LocalCache.make(inMemory: true)`。
- 界面测试（XCUITest，`TravelPaperUITests/`）：继承 `TPUITestCase`。`try await launch(.init(scenario: "default", tripDay: "1 16:00", cover: "busy"))` 先把假后端恢复成网页规格截图的那个状态，再启动 App；`snap("<段>", "<页>--<状态>")` 截图存进 `Screenshots/<段>/`。场景和设置照 `frontend/scripts/visual-spec/states.mjs` 里同名的状态。`TP_OPEN_BOOK` 可以直接进到示例之旅（id 见假后端 `/api/v1/books`）。
- 链接：界面测试用调试版 `TP_OPEN_LINK=<完整地址>`，走和通用链接同一个入口（`XCUIDevice.shared.system.open` 在模拟器上会把 https 地址交给 Safari，没有验证过的 AASA，不用它）；路径的认法由单元测试核对（`JoinTests`）。
- 跑：`scripts/build.sh test -only-testing:TravelPaperTests`；界面测试先起假后端 `node Tools/MockServer/server.mjs`。全部：`scripts/ci.sh`。
- 并排对照：`swift scripts/side-by-side.swift <段> <输出目录>`。
- `scripts/ci.sh` 后面可以跟 `-only-testing` / `-skip-testing`；CI 把测试分到四台机器，另有一台编译发布版（`.github/workflows/ios.yml`，新加的测试类不用登记，在「rest」那一台跑）。
- CI 失败时：`build/xcodebuild.log` 里搜「失败时的界面」（提示、键盘、界面树）；`build/mock.log` 是假后端的请求记录（`--log-requests`）。本机模仿慢机器：假后端加 `--delay <毫秒>`。
- 假后端启动时把网页的假数据代码编译一次，每次恢复只在内存里重新执行；改了 `frontend/src/mocks` 要重启它。
- 对着真的后端：`scripts/real-backend.sh`（Go、Docker）。测试用 App 真的那一套对象，「两台手机」是两份 `AppEnvironment`；`Tools/RealBackend/proxy.mjs` 的 `lose` 先转给后端再断开，`refuse` 不转，数目都到服务端去数。没有 `TP_REAL_URL` 时这几组不跑。
- 路段的「还是用我的」在 `LegForm.onto(_:mine:base:)` 合并：我没改的栏用对方的，花费和「每人／合计」算一栏。

## 不做的

推送、小组件、iPad 专门布局、Apple Watch；设计文档 §2 之外的依赖；连线上站点。
