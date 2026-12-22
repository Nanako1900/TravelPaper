# TravelPaper iOS

旅书的原生 iPhone App。SwiftUI，Swift 6 严格并发，最低 iOS 18，只做 iPhone 竖屏。
产品和界面以网页版为准：[设计文档](../docs/design/2026-12-21-ios-app.md)、[ui.md](../docs/design/ui.md)、[逐页视觉规格](../docs/design/reference/README.md)。进度见 [PROGRESS.md](PROGRESS.md)。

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

   开发登录只在调试版里有，只连本机：App 把会话 cookie 存在钥匙串里，写请求带 `X-TP-CSRF`。正式的「用 Nanako 登录」等后端给 App 的会话接口（B9）上线后接上。

### 调试版的开关（环境变量，只在调试版生效）

| 变量 | 作用 |
|---|---|
| `TP_SERVER_URL` | 换后端地址，例如假数据后端 `http://127.0.0.1:5318` |
| `TP_FIXED_NOW` | 固定「现在」，ISO 8601，例如 `2026-12-01T10:00:00+09:00` |
| `TP_RESET=1` | 启动时清掉钥匙串里的会话、离线缓存和存在手机上的凭证 |
| `TP_IN_MEMORY_STORE=1` | 离线缓存只放内存，凭证放临时目录（断网重开的界面测试不设它） |
| `TP_OPEN_BOOK` | 登录后直接打开这本书（书的 id） |
| `TP_OPEN_LINK` | 启动时打开一个站点地址，和通用链接走同一条路，例如 `http://127.0.0.1:5318/join/sample-invite-token`（没登录也能看邀请的封面；要登录的页面登录后再去）。和 `TP_OPEN_BOOK` 一起时写 `activity` / `history` 是推入那一页 |
| `TP_PICKER_SAMPLES` | 图册「从相册选」不开系统选择器，直接上传画出来的几张图，例如 `示例-湖.png:120,170,210`（界面测试的参考图用） |

### 真机和发布版

签名不进仓库。复制 `Config/Signing.example.xcconfig` 为 `Config/Signing.local.xcconfig`（已在 `.gitignore`），填自己的 `DEVELOPMENT_TEAM`、`TP_BUNDLE_ID` 和发布版要连的站点 `TP_RELEASE_SERVER_URL`，再 `xcodegen generate`。调试版不读 `TP_RELEASE_SERVER_URL`，只连 `TP_DEBUG_SERVER_URL`（默认本机 8080；真机调试时写这台 Mac 的局域网地址）。开发登录只在调试版、并且后端在本机或局域网时出现。

### 通用链接（邀请链接直接打开 App）

邀请链接 `https://<站点>/join/<token>` 在装了 App 的手机上直接打开 App 的「加入」页，靠 Associated Domains。仓库里不开（`TP_ASSOCIATED_DOMAIN`、`TP_ENTITLEMENTS` 都是空的，不带任何 entitlements，模拟器和 CI 不用签名）。所有者要用时：

1. 在 `Config/Signing.local.xcconfig` 里填 `TP_ASSOCIATED_DOMAIN = <站点的域名>`（不带 `https://`）和 `TP_ENTITLEMENTS = Config/AssociatedDomains.entitlements`，再 `xcodegen generate`。开发者账号里这个 App ID 要打开 Associated Domains。
2. 站点在 `https://<站点的域名>/.well-known/apple-app-site-association` 放一个 JSON（`Content-Type: application/json`，不跳转）：

   ```json
   {"applinks": {"details": [{"appIDs": ["<TEAM_ID>.<TP_BUNDLE_ID>"], "components": [{"/": "/join/*"}]}]}}
   ```

   `<TEAM_ID>` 只写在服务器上，不进这个仓库。只认 `/join/*`：其余的地址（分享页 `/s/…`、书里的页面）还在浏览器里打开。
3. App 收到的地址（`onContinueUserActivity(NSUserActivityTypeBrowsingWeb)`，以及 `onOpenURL`）只认连的服务器和这个域名，照网页的路由去那一页（`Features/Join/DeepLink.swift`）。真机上怎么验见 `DEVICE-CHECKLIST.md`。

## 检查

全部检查一条命令（CI 跑的也是它，见 `.github/workflows/ios.yml`）：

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

界面测试失败时：`build/xcodebuild.log` 里搜「失败时的界面」，是那个用例第一次失败那一刻的提示、键盘和界面树；`build/mock.log` 里是假后端每个请求的时刻、方法、路径、状态和耗时（`server.mjs --log-requests`，`ci.sh` 会带上，不记参数、请求头和内容）。CI 失败时这两个文件在 `ios-test-results` 里。`ci.sh` 后面可以跟 `-only-testing:…`、`-skip-testing:…`，只跑一部分测试。

`build.sh` 默认用 `iPhone 17e` 模拟器（390 点宽，和规格截图一样），可以用 `TP_DESTINATION` 换。跑测试前它还会把十张画出来的示例风景（`scripts/sample-photos.swift`，没有人）放进那台模拟器的相册（已经有了就不放），图册「选十张上传」的界面测试要用。

只有真机能验的（锁屏、App 被系统收回、弱网、真实 HEIC 和 ProRAW、相机）列在 `DEVICE-CHECKLIST.md`。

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
