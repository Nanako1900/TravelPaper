# iOS 进度

> 接续时只读这个文件和 `git log`。任务书：`docs/prompts/ios/02-build-all.md`；长期规则：`docs/prompts/ios/00-lead.md`。
> 分支 `ios/app`，一个 PR。每次提交都更新这里。

## 现在

- 做完：第 2 段「今天与行程（只读）」的 A 部分「今天」。
- 下一步：第 2 段 B 部分「行程与日程详情」。B 做好之后，把 `Features/Today/BookLinks.swift` 里 `.day`、`.item`、`.itemByID`、`.route` 的占位换成真正的页面。

## 八段

### 1. 地基
- [x] 接口代码生成：`scripts/generate-api.sh`（规范化契约 → swift-openapi-generator），`--check` 核对一致
- [x] 文案导出：`Tools/Copy/export-copy.mjs`（网页 `src/copy` → String Catalog + `Copy.generated.swift`）
- [x] 假数据后端：`Tools/MockServer/server.mjs`（网页 `src/mocks` 跑成本机 HTTP 服务，时钟固定在规格那一刻）
- [x] 工程骨架：`project.yml`、xcconfig、能编译
- [x] 主题令牌：颜色、字号、间距、圆角
- [x] 接口客户端封装：鉴权层、错误结构、网络状态
- [x] 离线缓存地基：SwiftData、白名单、去秘密字段、按人归属
- [x] 主题核对测试（`ThemeTests`：色值、字号、圆角、间距对 index.css，ui.md §3 的每个色都有令牌）
- [x] 组件库（ui.md §6 的 24 个，`Components/`）与调试版组件总览页（我的旅书底部「组件总览」，截图模式不显示）
- [x] 登录（开发登录；「用 Nanako 登录」等 B9）、我的旅书（含空、出错、加载、最近删除）、开一本（校验、开好之后）、书内五个标签、找不到这本书
- [x] 单元测试：错误映射、缓存策略与离线缓存、鉴权、读取状态、金额、日期、名字、开一本的校验
- [x] 界面测试与截图：`Screenshots/foundation/` 10 个状态
- [x] CI：`.github/workflows/ios.yml`（`scripts/ci.sh`）
- [x] `ios/README.md`
- [x] 自我评审（换上下文读了一遍：修了 401 不回登录页、调试版可能连到正式站点、同行人按序号排导致错位、开一本的重试会重复开书和开好后列表不刷新、多出来的 60 天限制、启动时 429 被当成没登录、书的概览出错没有重试、README 和 CI 选模拟器的问题）

### 2. 今天与行程（只读）
- [x] A 今天：出发前、路上、回来后三个阶段，封面的虚化背景，和你有关，待整理入口，邀请面板（`Features/Today/`）
- [x] A 预订清单的「我来订」「标为已订」：带 If-Match、Idempotency-Key、X-TP-CSRF，成功后可撤回（`Store/ChangeSets.swift`），版本冲突时让人选
- [x] A 页面状态：加载骨架、出错重试、离线时的旧数据说明、归档的书不出现写入入口
- [x] A 单元测试（`TodayTests`，照网页 dayPosition、routeSegments、attention、预订行的测试）与界面测试、截图（`Screenshots/reading/` 8 个状态，另有归档的书的界面测试）
- [x] 修：生成的代码把请求头的值做百分号编码（`If-Match: "3"` 发成 `%223%22`），`HeaderValueMiddleware` 还原
- [ ] B 行程、日程详情
- [ ] C 这一天怎么走、预订清单、配图、离线

### 3. 账本
- [ ] 未开始

### 4. 图册
- [ ] 未开始

### 5. 手动编辑
- [ ] 未开始

### 6. 动态、历史、AI、设置
- [ ] 未开始

### 7. 旅书
- [ ] 未开始

### 8. 收尾
- [ ] 未开始

## 已知问题

- 撤回提示（toast）挂在根视图上，面板（sheet）打开时会被面板盖住。目前会弹出撤回提示的写入都不在面板里；到第 5 段在面板里写入时再处理。

- 开好之后的「让你的 AI 来建」卡片里少一行「你的 AI 还碰不到这本书 / 去加上这本」：要读 AI 连接，第 6 段做「连接 AI」时补上。
- 「开一本」的日期用系统的日期选择器：点「选日期」先填今天（回来默认跟出发同一天），再点开选。界面测试只点了「选日期」，所以截图里是 12/1–12/1 的一天，网页参考图是 12/19–12/20。
- 我的旅书的加载截图：App 已经知道是谁（问候和标题已经出来），只有书的列表是骨架；网页是整页骨架。

- 「记一笔」「拍一张」「加封面」「换封面」「设置」「待整理」「连接 AI」，以及某一天、某一项、这一天怎么走、账本里的去处，现在都推入占位页（`BookLinks.swift`，各自的段落做好后换掉）。「记一笔」「拍一张」的浮条在第 3、4 段接上。
- 今天的截图只有第一屏，网页参考图是整页；往下滚的部分人工对照过（出发前、路上）。
- 有封面时封面一直画到状态栏后面，比网页多出状态栏那一截，图看起来放大约 1.14 倍；状态栏在没往下滚时用白字。
- 端口 5318 上已经在跑的假后端是改动前启动的，封面还是 SVG（App 显示不出来）。重启它之后才会给 PNG；界面测试用的是改动后的副本（5319）。

- 生成器（swift-openapi-generator 1.14.4）不认识 OpenAPI 3.1 的可空写法，会整条跳过属性。`Tools/APIGen/normalize-openapi` 在生成前改写契约（见文件头的说明），`generate-api.sh` 在仍有被跳过的 schema 时失败。剩一处不影响类型的警告：`ChangeValue.oneOf[3].items`（不限类型的数组元素）。

## 假设

1. **接口代码提交进仓库**（`TravelPaper/API/Generated/`，约 5 MB，`.gitattributes` 标为生成物）。不用 Xcode 的构建插件：插件要在 Xcode 里点「信任」，CI 和命令行要加跳过校验的参数；提交生成物后评审能直接看到契约变化带来的类型变化，CI 用 `generate-api.sh --check` 保证一致。
2. **生成前规范化契约**：可空属性生成为可选类型；去掉 `additionalProperties: false`（宽松读取：后端加字段不会让已经装在手机上的 App 解码失败）；响应头一律可选；`if/then/else`、`not` 等校验规则交给服务端。
3. **工具包依赖 Yams**（MIT），只在 `Tools/APIGen` 里、只在开发机和 CI 上运行，不进 App。它本来就是 Apple 生成器的依赖，版本与之相同。App 本身只依赖 swift-openapi-runtime、swift-openapi-urlsession、swift-http-types（Apple）。
4. **文案从网页导出**，键名是网页 `src/copy` 的「导出名.路径」。网页里带判断的文案函数（23 个）不导出，App 用导出的其他文案拼，清单在 `Copy.generated.swift` 末尾。只在 App 里用的文案放 `Resources/copy-ios.json`。
5. **界面测试和截图连网页版的假数据后端**（`Tools/MockServer`），数据和网页规格截图完全相同。需要先在 `frontend/` 下 `npm ci`，只读网页源码。
6. **开发登录的 cookie 由 App 自己管**：从 `Set-Cookie` 收进钥匙串，自己加 `Cookie` 头，不用系统 cookie 存储（会落盘），也避开「Secure cookie 不在 http 上发送」。
7. 只认网页会话的接口在契约里把 `X-TP-CSRF` 写成必填参数，调用时传占位值 `APIClient.csrfFromSession`，由鉴权层换成真值。
8. **`allOf` 展开成平的结构**：契约里 `Book`、`BookListEntry`、`CursorList` 等用 `allOf` 组合，生成器会生成 `value1/value2` 的嵌套；规范化时把只含对象的 `allOf` 合成一个对象，同名属性取更具体的那个。
9. **时间戳宽松解析**：带不带小数秒的 ISO 8601 都认（`API/DateCoding.swift`）。
10. **页面标题**：标签页的第一页和弹出的表单用页面里自己的标题（24/32 粗，和网页一样随内容滚走）；推入的页面用系统导航栏（返回手势），标题字号照 ui.md 设成 24 粗。
11. **找不到这本书**：原生没有地址栏，书打不开（不存在、删掉了、我已经不在里面）时回到我的旅书，顶上显示网页「找不到这一页」的文案。
12. **截图用 iPhone 17e 模拟器**：390 点宽，和网页规格同宽；截图存成 @2x，和参考图像素一致。
14. **开发登录只对本机或局域网的后端出现**（回环、`*.localhost`、`*.local`、私有 IPv4 段），调试版的地址用 `TP_DEBUG_SERVER_URL`，发布版用 `TP_RELEASE_SERVER_URL`，两者分开，本机签名配置里填了正式站点也不会让调试版连过去。
15. **开一本不限天数**：和网页 `formSchema.ts` 一样只查先后，上限交给服务端（目前 366 天）。
13. 未认领同行人的头像读作「名字（还没登录）」：网页里是带判断的函数，App 用 `copy-ios.json` 的 `ui.avatarLabelUnclaimed`，文字与网页相同。
16. **网页里带判断、但被导出了一个分支的文案函数**（`today.countdown`、`today.bookingsLeft`、`today.during.heading`、`today.compare.*`、`today.check.*`、`attention.*` 日期为空时、待整理的条数）：其他分支写进 `copy-ios.json`，在 `TodayCopy`、`TodayLogic.attentionText` 里照网页的判断拼，文字与网页相同，单元测试逐字核对。
17. **书内页面之间的链接集中在 `BookLink`**（对应网页 `routes.*`），还没做的页面推入占位页。
18. **假后端把 SVG 封面转成 PNG**（`Tools/MockServer/server.mjs`，用 macOS 自带的 qlmanage 和 sips）：契约里附件只有 JPEG、PNG、PDF，网页假数据里的 SVG 封面 App 解不出来。JSON 里的 `mime` 一起改成 `image/png`。
19. **邀请面板只读**，和网页 `InviteSheet` 一样：看链接、复制、分享。开关和重置邀请在设置里（第 6 段）。
20. **封面的虚化照网页 CSS 的数值**（3、8、18 点），不照网页截图去调：无头浏览器画出来的 backdrop-filter 比 CSS 写的淡。
21. **「记一笔」浮条用 `safeAreaInset` 挂在每个标签的导航栈上**（只在路上、没归档时），不放进今天的滚动内容里，这样推入的页面也看得到，和网页的浮条一致。
22. **截图规格里的 `tripDay` 从 0 数起**（0 是出发那天 12/10），和网页 `devClock` 一样；`UITestBase.clock(for:)` 改成 `10 + n`。
23. **回来之后的「我的花费」只在服务端说已经结清时才读**（网页 `useSettled`），App 不自己算结清。
24. **字号调到「辅助功能」那几档时**，书名一栏和右上的操作上下排，有按钮的行（预订、待整理）文字和按钮上下排；头像圈里的字不跟着放大。
