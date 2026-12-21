# iOS 进度

> 接续时只读这个文件和 `git log`。任务书：`docs/prompts/ios/02-build-all.md`；长期规则：`docs/prompts/ios/00-lead.md`。
> 分支 `ios/app`，一个 PR。每次提交都更新这里。

## 现在

- 在做：第 1 段「地基」。
- 下一步：组件库 → 登录与我的旅书 → 开一本 → 书内五个标签 → 离线缓存测试 → CI → README → 截图对照。

## 八段

### 1. 地基
- [x] 接口代码生成：`scripts/generate-api.sh`（规范化契约 → swift-openapi-generator），`--check` 核对一致
- [x] 文案导出：`Tools/Copy/export-copy.mjs`（网页 `src/copy` → String Catalog + `Copy.generated.swift`）
- [x] 假数据后端：`Tools/MockServer/server.mjs`（网页 `src/mocks` 跑成本机 HTTP 服务，时钟固定在规格那一刻）
- [x] 工程骨架：`project.yml`、xcconfig、能编译
- [x] 主题令牌：颜色、字号、间距、圆角
- [x] 接口客户端封装：鉴权层、错误结构、网络状态
- [x] 离线缓存地基：SwiftData、白名单、去秘密字段、按人归属
- [ ] 主题核对测试（色值对 ui.md 与 index.css）
- [ ] 组件库（ui.md §6，24 个）与调试版组件总览页
- [ ] 登录、我的旅书、开一本、书内五个标签
- [ ] 单元测试：错误映射、缓存策略、鉴权、会话
- [ ] 界面测试与截图（foundation/ 的 10 个状态）
- [ ] CI：`.github/workflows/ios.yml`
- [ ] `ios/README.md`
- [ ] 自我评审

### 2. 今天与行程（只读）
- [ ] 未开始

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

- 生成器（swift-openapi-generator 1.14.4）不认识 OpenAPI 3.1 的可空写法，会整条跳过属性。`Tools/APIGen/normalize-openapi` 在生成前改写契约（见文件头的说明），`generate-api.sh` 在仍有被跳过的 schema 时失败。剩一处不影响类型的警告：`ChangeValue.oneOf[3].items`（不限类型的数组元素）。

## 假设

1. **接口代码提交进仓库**（`TravelPaper/API/Generated/`，约 5 MB，`.gitattributes` 标为生成物）。不用 Xcode 的构建插件：插件要在 Xcode 里点「信任」，CI 和命令行要加跳过校验的参数；提交生成物后评审能直接看到契约变化带来的类型变化，CI 用 `generate-api.sh --check` 保证一致。
2. **生成前规范化契约**：可空属性生成为可选类型；去掉 `additionalProperties: false`（宽松读取：后端加字段不会让已经装在手机上的 App 解码失败）；响应头一律可选；`if/then/else`、`not` 等校验规则交给服务端。
3. **工具包依赖 Yams**（MIT），只在 `Tools/APIGen` 里、只在开发机和 CI 上运行，不进 App。它本来就是 Apple 生成器的依赖，版本与之相同。App 本身只依赖 swift-openapi-runtime、swift-openapi-urlsession、swift-http-types（Apple）。
4. **文案从网页导出**，键名是网页 `src/copy` 的「导出名.路径」。网页里带判断的文案函数（23 个）不导出，App 用导出的其他文案拼，清单在 `Copy.generated.swift` 末尾。只在 App 里用的文案放 `Resources/copy-ios.json`。
5. **界面测试和截图连网页版的假数据后端**（`Tools/MockServer`），数据和网页规格截图完全相同。需要先在 `frontend/` 下 `npm ci`，只读网页源码。
6. **开发登录的 cookie 由 App 自己管**：从 `Set-Cookie` 收进钥匙串，自己加 `Cookie` 头，不用系统 cookie 存储（会落盘），也避开「Secure cookie 不在 http 上发送」。
7. 只认网页会话的接口在契约里把 `X-TP-CSRF` 写成必填参数，调用时传占位值 `APIClient.csrfFromSession`，由鉴权层换成真值。
