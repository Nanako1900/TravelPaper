# TravelPaper iOS

旅书的原生 iPhone App。SwiftUI，Swift 6 严格并发，最低 iOS 18，只做 iPhone 竖屏。
行为以[产品设计](../docs/design/2026-12-19-product-design.md)、[App 的设计文档](../docs/design/2026-12-21-ios-app.md)和[契约](../docs/contract/)为准，网页版只作参考；样子照 [ui.md](../docs/design/ui.md) 和[逐页视觉规格](../docs/design/reference/README.md)。进度见 [PROGRESS.md](PROGRESS.md)。

## 从一台干净的 Mac 到在模拟器里登录

1. 装 Xcode（26 或更新），打开一次接受许可，再让命令行工具指向它：

   ```sh
   sudo xcode-select -s /Applications/Xcode.app/Contents/Developer
   xcodebuild -runFirstLaunch
   ```

   在 Xcode › Settings › Components 里装一个 iOS 模拟器运行时。

2. 装 XcodeGen 和 Node（22 或更新）：

   ```sh
   brew install xcodegen node
   ```

3. 装网页的依赖。App 不用网页的代码，但假数据后端和文案导出直接读网页的源码：

   ```sh
   cd frontend && npm ci && cd ..
   ```

4. 生成工程（`.xcodeproj` 不进仓库）：

   ```sh
   (cd ios && xcodegen generate)
   ```

5. 选一个后端：

   - **假数据后端**（不需要数据库，数据和网页的规格截图一样，是「示例之旅」）：

     ```sh
     node ios/Tools/MockServer/server.mjs          # 127.0.0.1:5318
     ```

     然后复制 `ios/Config/Signing.example.xcconfig` 为 `ios/Config/Signing.local.xcconfig`（不进仓库），写一行 `TP_DEBUG_SERVER_URL = http:/$()/127.0.0.1:5318`，再 `(cd ios && xcodegen generate)`。（在 Xcode 的 Scheme 里加环境变量也行，但每次 `xcodegen generate` 会被重置。）

     「直接登录」填 `阿树` 或 `小禾`，看到的就是那位的书；填别的名字仍是阿树的。一次只有一个人登录着。

   - **本机的开发后端**（需要 Go 和 Docker，细节见 [backend/README.md](../backend/README.md)），监听 `127.0.0.1:8080`，调试版默认就连这里，不用设置：

     ```sh
     cd backend
     make init-env              # 只在第一次
     set -a; . ./.env; set +a
     make db-up && make migrate
     AUTH_MODE=dev make seed    # 示例之旅
     make run
     ```

6. 打开 `ios/TravelPaper.xcodeproj`，选一个 iPhone 模拟器，运行。在登录页下方「开发模式登录」里填一个名字（例如 `阿树`），点「直接登录」，就进到「我的旅书」。

   开发登录只在调试版里有，只连本机：App 把会话 cookie 存在钥匙串里，写请求带 `X-TP-CSRF`。正式的「用 Nanako 登录」见下面「正式登录」。

### 调试版的开关（环境变量，只在调试版生效）

| 变量 | 作用 |
|---|---|
| `TP_SERVER_URL` | 换后端地址，例如假数据后端 `http://127.0.0.1:5318` |
| `TP_FIXED_NOW` | 固定「现在」，ISO 8601，例如 `2026-12-01T10:00:00+09:00` |
| `TP_APP_LOGIN=1` | 打开正式登录、关掉开发登录（只对 https 或本机的后端有用）。假数据后端里有一份假的正式登录，登录的总是阿树 |
| `TP_RESET=1` | 启动时清掉钥匙串里的会话、离线缓存和存在手机上的凭证 |
| `TP_IN_MEMORY_STORE=1` | 离线缓存只放内存，凭证放临时目录（断网重开的界面测试不设它） |
| `TP_OPEN_BOOK` | 登录后直接打开这本书（书的 id） |
| `TP_OPEN_LINK` | 启动时打开一个站点地址，和通用链接走同一条路，例如 `http://127.0.0.1:5318/join/sample-invite-token`（没登录也能看邀请的封面；要登录的页面登录后再去）。和 `TP_OPEN_BOOK` 一起时写 `activity` / `history` 是推入那一页 |
| `TP_SHOW_LINKS=1` | 要在别的 App 里打开的网址（「导航」等）不真的打开，写在提示里（界面测试用） |
| `TP_PICKER_SAMPLES` | 图册「从相册选」不开系统选择器，直接上传画出来的几张图，例如 `示例-湖.png:120,170,210`（界面测试的参考图用） |

### 真机和发布版

签名不进仓库。复制 `Config/Signing.example.xcconfig` 为 `Config/Signing.local.xcconfig`（已在 `.gitignore`），填自己的 `DEVELOPMENT_TEAM`、`TP_BUNDLE_ID` 和发布版要连的站点 `TP_RELEASE_SERVER_URL`，再 `xcodegen generate`。调试版不读 `TP_RELEASE_SERVER_URL`，只连 `TP_DEBUG_SERVER_URL`（默认本机 8080；真机调试时写这台 Mac 的局域网地址）。真机连假数据后端：`node ios/Tools/MockServer/server.mjs --host 0.0.0.0`，`TP_DEBUG_SERVER_URL` 写 `http:/$()/<Mac 的局域网地址>:5318`，用完停掉。后端自己的开发登录（`AUTH_MODE=dev`）只许监听本机地址，真机连不上。开发登录只在调试版、并且后端在本机或局域网时出现。

### 正式登录（「用 Nanako 登录」）

App 这一侧写好了，后端给 App 的会话接口（B9）也合并了，地址和字段照契约对过；所有者在 TestFlight 上试过，没有问题；自动测试只用假的服务端。

一个开关：xcconfig 的 `TP_APP_LOGIN`，仓库里是 `NO`。关着时发布版不放登录按钮，只说「这个版本还不能用 Nanako 登录」；调试版用开发登录。打开之后只有正式登录，没有开发登录。它只对 `https` 的站点有用（调试版另外准许本机）。

后端部署并配置好以后：

1. 契约以后有变时改 `TravelPaper/API/Auth/AppLoginContract.swift`（地址、参数名和字段名全在这一个文件里），假数据后端里的那一份（`Tools/MockServer/server.mjs` 的 `appSession`）跟着改。
2. 在服务器的 `APP_REDIRECT_URIS` 里登记 App 的回调地址，逐字是 `<TP_BUNDLE_ID>:/login/callback`（例如 `org.example.travelpaper:/login/callback`）。
3. 在本机的 `Config/Signing.local.xcconfig` 里写 `TP_APP_LOGIN = YES`，`xcodegen generate`，在真机上照 `DEVICE-CHECKLIST.md` 走一遍登录、退出、换人。
4. 都通过以后，把 `Config/Shared.xcconfig` 里的 `TP_APP_LOGIN` 改成 `YES`。

令牌只在钥匙串里（只在这台设备上，不进备份），请求带 `Authorization` 头。登录窗口不和 Safari 共用 cookie，所以退出后再登录会重新问是谁。回调用自定义协议名，靠 PKCE、`state` 和「协议名不登记在 Info.plist」防冒领；换成 `https` 的回调更稳，要所有者在 Associated Domains 里加 `webcredentials:<域名>`，站点的 `apple-app-site-association` 也要有 `webcredentials` 一节。

### 通用链接（邀请链接直接打开 App）

邀请链接 `https://<站点>/join/<token>` 在装了 App 的手机上直接打开 App 的「加入」页，靠 Associated Domains。仓库里不开（`TP_ASSOCIATED_DOMAIN`、`TP_ENTITLEMENTS` 都是空的，不带任何 entitlements，模拟器和 CI 不用签名）。所有者要用时：

1. 在 `Config/Signing.local.xcconfig` 里填 `TP_ASSOCIATED_DOMAIN = <站点的域名>`（不带 `https://`）和 `TP_ENTITLEMENTS = Config/AssociatedDomains.entitlements`，再 `xcodegen generate`。开发者账号里这个 App ID 要打开 Associated Domains。
2. 后端配置 `IOS_APP_ID_PREFIX`（团队标识）和 `IOS_BUNDLE_ID`，站点就会在 `https://<站点的域名>/.well-known/apple-app-site-association` 回答下面这样的 JSON（`Content-Type: application/json`，不跳转）：

   ```json
   {"applinks": {"details": [{"appIDs": ["<TEAM_ID>.<TP_BUNDLE_ID>"], "components": [{"/": "/join/*"}]}]}}
   ```

   `<TEAM_ID>` 只写在服务器上，不进这个仓库。只认 `/join/*`：其余的地址（分享页 `/s/…`、书里的页面）还在浏览器里打开。
3. App 收到的地址（`onContinueUserActivity(NSUserActivityTypeBrowsingWeb)`，以及 `onOpenURL`）只认连的服务器和这个域名，照网页的路由去那一页（`Features/Join/DeepLink.swift`）。真机上怎么验见 `DEVICE-CHECKLIST.md`。

## 归档、上传到 TestFlight

由所有者在自己的 Mac 上做，仓库和 CI 都不签名、不上传。每一步都不需要改仓库里的文件。

### 只做一次

1. 加入 Apple Developer Program。在 [developer.apple.com](https://developer.apple.com/account) 的 Certificates, Identifiers & Profiles › Identifiers 新建一个 App ID：类型 App，Bundle ID 选 Explicit，填自己的标识（例如 `com.example.travelpaper`，用自己的域名倒写）。要用邀请的通用链接就勾上 Associated Domains，别的能力都不用。
2. 在 [App Store Connect](https://appstoreconnect.apple.com) › 我的 App › 新建 App：平台 iOS，主要语言「简体中文」，套装 ID 选上一步的，SKU 随便写一个自己认得的。
3. 填签名配置。复制模板（复制出来的文件在 `.gitignore` 里，不会进仓库）：

   ```sh
   cp ios/Config/Signing.example.xcconfig ios/Config/Signing.local.xcconfig
   ```

   在 `Signing.local.xcconfig` 里写（行首不要留 `//`）：

   ```
   TP_BUNDLE_ID = <第 1 步的 Bundle ID>
   DEVELOPMENT_TEAM = <十位的团队标识：开发者网站 Membership 页的 Team ID>
   TP_RELEASE_SERVER_URL = https:/$()/<站点的域名>
   ```

   - 地址里的 `//` 要写成 `/$()/`：`//` 在 xcconfig 里是注释，直接写会只剩 `https:`。结尾不带斜杠。
   - 要通用链接时再加两行，见上面「通用链接」：`TP_ASSOCIATED_DOMAIN = <站点的域名>`、`TP_ENTITLEMENTS = Config/AssociatedDomains.entitlements`。
   - 签名方式是自动（`CODE_SIGN_STYLE = Automatic`）：证书和描述文件由 Xcode 建和管，不用自己下载。
4. 在 Xcode › Settings › Accounts 里登录这个开发者账号。

### 每次上传

1. 切到要发的提交，工作区是干净的，`ios/scripts/ci.sh` 全部通过。
2. 换版本号：`ios/project.yml` 里 `MARKETING_VERSION` 是给人看的版本（`0.1.0`），`CURRENT_PROJECT_VERSION` 是构建号。同一个版本里，构建号每次上传都要比上一次大，否则 App Store Connect 不收。改了就照常提交。
3. 生成工程，并核对发布版要连哪里、用哪个标识：

   ```sh
   (cd ios && xcodegen generate)
   xcodebuild -project ios/TravelPaper.xcodeproj -scheme TravelPaper -configuration Release -showBuildSettings \
     | grep -E ' (TP_SERVER_URL|TP_DEV_LOGIN|TP_APP_LOGIN|PRODUCT_BUNDLE_IDENTIFIER|DEVELOPMENT_TEAM|MARKETING_VERSION|CURRENT_PROJECT_VERSION) ='
   ```

   `TP_SERVER_URL` 要是完整的 `https://…`，`TP_DEV_LOGIN` 要是 `NO`，`TP_APP_LOGIN` 要是 `YES`。地址是空的话，装上以后只会显示「这个版本没有配置要连的站点」。
4. 用 Xcode 打开 `ios/TravelPaper.xcodeproj`，运行目标选 **Any iOS Device (arm64)**（选着模拟器时「Archive」是灰的），菜单 Product › Archive。归档用的是 Release 配置。
5. 归档好以后 Organizer 会打开（或者 Window › Organizer）。选刚才那一份：
   - 先点 **Validate App**，有问题在这里就会说；
   - 再点 **Distribute App › TestFlight & App Store**（只给团队里的人测就选 TestFlight Internal Only），一路用默认的选项，Upload。
6. 过几分钟到半小时，构建会出现在 App Store Connect › 这个 App › TestFlight。出口合规不会再问：`Info.plist` 里已经写了 `ITSAppUsesNonExemptEncryption = NO`（App 只用系统自带的 HTTPS 和哈希）。
7. 加测试的人：「内部测试」里是 App Store Connect 的成员，处理完就能装；「外部测试」（邮箱或公开链接）第一次要过 Beta 版审核，要写测试说明、反馈邮箱，并给审核员一个能登录的账号。
8. 手机上装 TestFlight，装好以后照 [DEVICE-CHECKLIST.md](DEVICE-CHECKLIST.md) 走一遍。

想用命令行代替第 4、5 步：

```sh
cd ios
xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaper -configuration Release \
  -destination 'generic/platform=iOS' -archivePath build/TravelPaper.xcarchive -allowProvisioningUpdates archive
```

然后双击 `build/TravelPaper.xcarchive` 在 Organizer 里打开，接着第 5 步。

**正式登录还没打开时不要发给别人**：发布版没有开发登录，`TP_APP_LOGIN` 是 `NO` 时装上也登录不进去（见上面「正式登录」）。

### 隐私清单和 App 隐私

`TravelPaper/Resources/PrivacyInfo.xcprivacy` 只写代码真的做的事。App Store Connect 的「App 隐私」问卷照同一张表填：都「用于 App 功能」、都「与用户身份关联」、都不用于跟踪。

| 数据 | 是什么 |
|---|---|
| 姓名 | 账号的显示名、书里同行人的名字 |
| 用户 ID | 登录后站点认得是谁 |
| 照片或视频 | 图册的原图（原文件照传，照片里自带的拍摄时间、位置等信息也在里面）、配图、小票和凭证的照片 |
| 其他财务信息 | 记的账、谁付的、怎么分、退税 |
| 其他用户内容 | 行程、地点、预订、备注、手记、凭证文件 |

这些只发到签名配置里写的那一个站点。没有分析、广告、崩溃上报，没有第三方 SDK（只有 Apple 的 OpenAPI 运行时）。

| 要写理由的系统接口 | 在哪用 | 理由代码 |
|---|---|---|
| UserDefaults | 记住每本书上次记账用的类别（`ExpenseSheetModel`） | `CA92.1`：只读写 App 自己的 |
| 文件时间 | 清理没传完就被丢下的照片副本，看它多久没动过（`UploadStore.sweep`） | `C617.1`：App 自己容器里的文件 |

没有用到磁盘空间、开机时间、键盘列表这几类。改了存的东西、上传的内容或者用到新的系统接口时，清单、这两张表和问卷一起改。

### 图标

`Resources/Assets.xcassets/AppIcon.appiconset/icon-1024.png` 由网页的图形画出来（`frontend/public/favicon.svg`，和 `frontend/public/icons/icon-512.png` 一样），1024×1024、不透明、直角，圆角由系统裁。网页的图标变了就重新画：

```sh
swift ios/scripts/app-icon.swift ios/TravelPaper/Resources/Assets.xcassets/AppIcon.appiconset/icon-1024.png
```

## 量性能

CI 不跑，改了照片墙、时间线或者启动的时候自己跑，前后比较：

```sh
node ios/Tools/MockServer/server.mjs            # 另一个终端里开着
ios/scripts/perf.sh
```

- `Tools/PerfServer` 站在假后端前面，把示例之旅放大：600 张照片（每张小图各取一次），一天 60 项。
- 方案 `TravelPaperPerformance`（`PerformanceTests`）用 `Performance` 配置构建：发布版的优化，加上调试版的启动参数。
- 每次先停着量五秒，再快滑：停着时的数是这台机器自己的抖动。
- 滑动由 App 自己每一帧记一次（`FrameMeter`，带 `TP_FRAME_LOG` 才有）：`hitch_ms_per_s` 是每滑一秒里迟到了多少毫秒，苹果的说法是 5 以下感觉不到、10 以上明显。看 `moving` 那一份（画面在动的帧）；`all` 里还有两次滑动之间 XCUITest 读界面占住主线程的时间，那时画面停着。冷启动用 `XCTApplicationLaunchMetric`，另有从进程开始到「今天」有内容的时间，由 App 自己记（`LaunchClock`）：从外面量会多出 XCUITest 等界面停下来、隔一秒看一次的两秒多。
- 模拟器用的是 Mac 的处理器，别的程序在忙时数会差几倍：只和同一台机器、差不多忙的时候比，不当作手机上的数。手机上用 Instruments 的 Animation Hitches 和 App Launch 量（DEVICE-CHECKLIST.md）。

## 检查

CI（`.github/workflows/ios.yml`）分两档：

- **平时**：改了 `ios/` 的 PR（由 `gate.yml` 调用），以及合并以后，只编译和跑单元测试（`ios/scripts/quick.sh`）。
- **整套**：下面的 `ci.sh` 加发布版编译，一个多小时，不自动跑。iOS 大更新合并前、发 TestFlight 前手动跑一次：`gh workflow run ios.yml --ref <分支>`。

平时那一档不查生成的接口代码和文案：契约或网页文案变了，下次动 iOS 时在本机跑表里的前两条。iOS 的改动尽量攒成一次大的。

全部检查一条命令：

```sh
ios/scripts/ci.sh
```

它依次做：

| 检查 | 单独运行 |
|---|---|
| 生成的接口代码和 `docs/contract/openapi.yaml` 一致 | `ios/scripts/generate-api.sh --check` |
| 文案和网页 `src/copy` 一致 | `node ios/Tools/Copy/export-copy.mjs --check` |
| 生成工程、构建，警告即错误 | `ios/scripts/build.sh build` |
| 单元测试 | `ios/scripts/build.sh test -only-testing:TravelPaperTests` |
| 界面测试（需要假数据后端在跑） | `ios/scripts/build.sh test -only-testing:TravelPaperUITests` |

另有一次不签名的发布版编译（警告即错误），不在 `ci.sh` 里，CI 的整套里用单独一台机器跑一遍（`release build (unsigned)`）：`ios/scripts/release-build.sh`。

假数据后端（`Tools/MockServer/`）跑的是网页的假数据；契约里有、网页假数据还没有的，日程和旅行日期在 `itinerary.mjs` 里补，「放进阅读页」在 `albumCover.mjs` 里补，网页有了就删掉；`ledger.mjs` 是给界面测试摆账本场景用的。

界面测试要让一个请求失败或者晚到时，用 `mock(.down, "路径的正则")`、`mock(.hold, …)`（`UITestBase`），不写路径是恢复。

界面测试失败时：`build/xcodebuild.log` 里搜「失败时的界面」，是那个用例第一次失败那一刻的提示、键盘和界面树；`build/mock.log` 里是假后端每个请求的时刻、方法、路径、状态和耗时（`server.mjs --log-requests`，`ci.sh` 会带上，不记参数、请求头和内容）。CI 失败时这两个文件在 `ios-test-results` 里。`ci.sh` 后面可以跟 `-only-testing:…`、`-skip-testing:…`，只跑一部分测试。

`build.sh` 默认用 `iPhone 17e` 模拟器（390 点宽，和规格截图一样），可以用 `TP_DESTINATION` 换。跑测试前它还会把十张画出来的示例风景（`scripts/sample-photos.swift`，没有人）放进那台模拟器的相册（已经有了就不放），图册「选十张上传」的界面测试要用。

字开到最大时每一页的样子在 `Screenshots/accessibility/`（`AccessibilityUITests`）；系统的无障碍检查是 `AccessibilityAuditUITests`。

只有真机能验的（锁屏、App 被系统收回、弱网、真实 HEIC 和 ProRAW、相机）列在 `DEVICE-CHECKLIST.md`。

### 对着真的后端走一遍

上面的检查用的都是假数据后端。改了接口层、离线发送、上传、冲突或者登录以后，合并前再跑一次真的（不在 CI 里，要 Go 和 Docker）：

```sh
ios/scripts/real-backend.sh          # 起后端、跑 RealBackendTests、收拾干净
ios/scripts/real-backend.sh serve    # 只起后端，一直开着；把打印的地址填进 TP_SERVER_URL，在模拟器里看
```

- 每次都是新的：自己的 Postgres 容器（`tp-ios-walk`，用 `TP_REAL_NAME` 换）、随机端口（`TP_REAL_PORT` 可以指定）、示例之旅。只监听本机，结束时都删掉；后端的日志留在 `build/real-backend/server.log`。不碰别的数据库，后端目录里什么也不写。
- App 和后端之间有一个小代理（`Tools/RealBackend/proxy.mjs`），测试让它把某一次的答案丢掉（服务端已经做完），或者根本不送到，然后去服务端数：账、小票、附件、照片、转账是不是正好一份。
- 测试是单元测试里的 `RealBackend*Tests.swift`，用 App 真的那一套对象，两台「手机」两个人；环境里没有 `TP_REAL_URL` 时跳过。
- 手动编辑（改旅行日期、改入住日、换类型、两个人同时改每一栏）在 `RealBackendEditTests.swift`；只跑这一组：`ios/scripts/real-backend.sh run scripts/build.sh test -only-testing:TravelPaperTests/RealBackendTests/EditComplete`。
- 界面测试 `RealBackendUITests` 用调试版把今天、行程、账本、图册、阅读页走一遍，要单独点名跑；给了 `TP_REAL_SHOTS` 就把截图写到那个目录（不进仓库）。

## 契约或网页文案变了以后

```sh
ios/scripts/generate-api.sh            # 重新生成 TravelPaper/API/Generated/
node ios/Tools/Copy/export-copy.mjs    # 重新生成 Localizable.xcstrings 和 Copy.generated.swift
```

两样生成物都提交进仓库。只在 App 里用的文案写在 `TravelPaper/Resources/copy-ios.json`。

## 截图

界面测试把每一页、每个状态的截图存到 `ios/Screenshots/<段名>/<页>--<状态>.png`（@2x），文件名和 `docs/design/reference/` 里网页版的一样。两边并排：

```sh
swift ios/scripts/side-by-side.swift foundation /tmp/side-by-side
```

## 目录

| 目录 | 内容 |
|---|---|
| `TravelPaper/App` | 入口、环境、配置、会话、导航 |
| `TravelPaper/API` | 生成的接口代码、客户端封装、鉴权层、错误结构 |
| `TravelPaper/Store` | 离线缓存（SwiftData）、读取状态、存在手机上的凭证 |
| `TravelPaper/Theme` | 颜色、字号、间距、圆角（照 `frontend/src/styles/index.css`） |
| `TravelPaper/Components` | ui.md §6 的组件 |
| `TravelPaper/Features` | 各页 |
| `TravelPaper/Resources` | 文案（从网页导出） |
| `Tools/` | 契约规范化与生成、假数据后端、文案导出 |
