# 开工前的环境自检

> 给 Codex。在正式开工（[02-build-all.md](02-build-all.md)）之前单独跑一次。目的：确认这台机器和你的权限设置，足够让你不停下来问人、一口气把整个 App 做完。

你是 TravelPaper 原生 iOS App 的负责人。现在不写功能，只做自检。仓库：https://github.com/Nanako1900/TravelPaper

## 规则

- 下面每一项都**实际执行**，不要凭推断说能行。
- 每一项记录：通过或不通过；执行的命令；不通过时的原始报错；过程中有没有弹出要人点确认的提示（有就算不通过，因为正式开工时没人在旁边点）。
- 某一项不通过时，继续做后面的，不要停。最后一起报告。
- 自检产生的东西全部清理干净：分支、PR、容器、进程、模拟器里装的东西、临时文件。只清理你自己建的。
- 不往 `main` 推任何东西，不改仓库里已有的文件。

## 要检查的

**A. 工具链**

1. `xcodebuild -version`、`xcrun simctl list devices available`。记下 Xcode 版本和可用的 iPhone 模拟器。
2. XcodeGen：没有就装（Homebrew）。记下版本。能装说明你有联网和写系统目录的权限。
3. Go、Node、Docker、`gh`、`git` 各自的版本。缺哪个装哪个，装不了的记下来。

**B. 写、编译、跑 iOS 工程**

4. 在仓库外的临时目录建一个最小的 SwiftUI 工程（XcodeGen 生成），加一个 Swift Package 依赖 `apple/swift-openapi-runtime`，用它验证 Swift Package Manager 能联网拉取。
5. `xcodebuild build` 到模拟器，再 `xcodebuild test` 跑一个单元测试和一个界面测试。
6. 启动模拟器，安装并打开这个 App，`xcrun simctl io booted screenshot` 截一张图，读回来确认不是黑屏。
7. 在这个 App 里往钥匙串写一个值再读出来（测试里做即可），确认模拟器里钥匙串可用。
8. 让 App 请求一次 `http://127.0.0.1:<端口>`（你临时起一个本地服务），确认模拟器能访问本机回环地址。

**C. 仓库里的后端和网页**

9. 按 `backend/README.md` 用 Docker 起开发数据库，迁移，`AUTH_MODE=dev` 下 `make seed`，启动后端。请求 `POST /auth/dev-login`、`GET /api/v1/me`、旅书列表，确认示例之旅在。
10. `frontend/` 下 `npm ci`，`npm run dev` 起假数据模式，`npx playwright install webkit`，用 WebKit 按 390 宽截一张任意页面的图。

**D. 长时间和后台**

11. 一条要跑 10 分钟以上的命令（例如 `sleep 660 && echo done`）能跑完，不被超时掐断。
12. 能在后台挂着一个进程（后端或开发服务器）的同时执行别的命令，之后按进程号把它停掉。

**E. GitHub**

13. `gh auth status`。记下登录的账号和令牌的权限范围，不要输出令牌本身。
14. 开分支 `ios/preflight`，加一个空提交，`git push`。
15. `gh pr create --draft` 开一个草稿 PR，在上面留一条评论，上传不了图片的话说明你打算怎样把截图放进 PR（例如把图提交进分支再在说明里引用）。实际按那个办法放一张图，确认能显示。
16. 新建 `.github/workflows/` 下的一个文件并推送，确认令牌有改工作流的权限（没有的话推送会被拒）。然后撤掉这个提交。
17. 关闭草稿 PR，删除远程和本地的 `ios/preflight` 分支。

**F. 你自己的设置**

18. 说明你现在的审批和沙箱设置：执行命令、联网、写工作目录之外的路径，各自是否需要人确认。
19. 说明你单次会话能连续工作多久、上下文快满时会发生什么、你打算怎样把进度留在仓库里以便接续。

## 报告

用中文，一张表：编号、检查项、通过或不通过、不通过的原因。然后两段话：

- **要所有者先做的事**：每一项不通过各对应一条具体的操作（改哪个设置、装什么、给哪个权限）。
- **你的判断**：现在能不能开始 [02-build-all.md](02-build-all.md) 并且中途不需要人。不能的话卡在哪。

全部通过之前，不要开始正式的工作。
