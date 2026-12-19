# TravelPaper 后端

B1 已接入[改动组引擎](docs/changes.md)、网页登录、我的旅书、同行人、邀请、移除与删书审批、行程、路段、预订、动态、撤回、确认、丢弃和回收站。B2 加入记账、汇率、分摊、结算、预算、退税和 CSV 导出。[OpenAPI](../docs/contract/openapi.yaml) 还列出了后续接口。

```sh
go test -tags=integration -race -count=1 -v ./test/contract
```

## 从新克隆启动

在仓库根目录开始。需要 Go 1.26（允许自动获取 `go.mod` 指定的补丁版本）、Make、OpenSSL、Docker 和支持 `up --wait` 的 Compose v2。以下命令适用于 sh、bash 和 zsh。

```sh
cd backend
make init-env
set -a
. ./.env
set +a
make db-up
make migrate
make run
```

`make init-env` 只在首次使用时运行，按 [.env.example](.env.example) 生成两个随机值，拒绝覆盖已有的 `.env`。文件只供本地使用，保持私密。新终端或修改配置后重新执行上面从 `set -a` 到 `set +a` 的三行。服务只读取环境变量。端口被占用时，先在 `.env` 改 `HTTP_PORT` 或 `POSTGRES_PORT`，再载入。

在另一个终端检查默认地址。

```sh
curl -i http://127.0.0.1:8080/api/v1/healthz
curl -i http://127.0.0.1:8080/api/v1/readyz
```

两者正常时都返回 200 和 `{"status":"ok"}`。前者检查进程，后者用时限 2 秒的 PostgreSQL Ping 检查连接。数据库不可用时后者返回 503，错误码为 `unavailable`，消息为 `service unavailable`。两个探针遇到不支持的方法都返回 405 `method_not_allowed` 和 `Allow: GET, HEAD`，请求体超限时返回 413 `payload_too_large`。用响应头 `X-Request-ID` 在标准错误的 JSON 日志中查找同一 `request_id`。默认记录访问日志，只记录路由模板，不记录查询参数、用户正文或凭证。

按 Ctrl+C 停止前台进程。编译后的服务收到 SIGTERM 或中断时最多等 10 秒让请求完成。在 `backend/` 执行 `docker compose down` 停止容器，保留本地数据库卷。保留对应的 `.env`，已有数据卷不会随新密码重新初始化。

### 登录与容器

默认开发方式只在容器中运行数据库，宿主机用 `make run` 启动服务。以 JSON 请求 `POST /auth/dev-login`，正文可用 `{"name":"阿树"}`。同一名字对应同一个开发账号。浏览器保留返回的 HttpOnly、Secure、SameSite=Lax 会话 cookie。用 `GET /api/v1/me` 读取 `csrf_token`，后续网页写请求带 `X-TP-CSRF`。会话使用后顺延 30 天，退出调用 `POST /auth/logout`。只能在受信任的本机上使用开发登录，避免把回环服务通过代理公开。

容器内的后端监听所有网卡，会拒绝开发登录。使用下面的命令前，先在部署环境中配置 `AUTH_MODE=nanako`、站点根地址及两个客户端参数，并将 `PUBLIC_URL` 加 `/auth/callback` 的完整地址在 [Nanako](https://docs.nanako.org/nanako/oauth2/) 登记。生产环境使用 HTTPS，设置 `ENVIRONMENT=production`。不要把真实凭据写入仓库。两个发布端口都只绑定宿主机的 `127.0.0.1`，容器内通过服务名 `db` 连接。

```sh
docker compose up -d --wait db
docker compose build backend
docker compose run --rm backend migrate up
docker compose up -d backend
docker compose logs -f backend
```

前端使用 `VITE_MOCK=off` 时，将后端 `PUBLIC_URL` 设为浏览器访问的前端源，例如 `http://localhost:5173`，以便邀请链接和登录回跳能打开前端页面。若后端直接托管构建产物，则配置 `STATIC_DIR` 并使用该站点的实际源。

### 本机示例与联调

在本机开发库完成 `make migrate` 后，使用 `AUTH_MODE=dev` 执行 `make seed`，再用 `PUBLIC_URL=http://localhost:5173 make run` 启动后端。前端在自己的目录内安装锁文件依赖，执行 `VITE_MOCK=off npm run dev`。Vite 默认把 `/api`、`/auth` 等转到本机 8080 端口。浏览器打开 `http://localhost:5173`，使用开发登录。

阿树、小禾可以打开《示例之旅》。行程从首次生成时的目的地当天起共五天。团团尚未认领，但已分配日程。种子脚本只通过改动组写入，第二个账号加入后关闭邀请。如果阿树已能看到同名旅书，脚本保留已有内容，返回 `created=false`。各命令独立提交，若中途出错，用新的空开发库重跑，避免覆盖手动编辑。

新建的示例账本按阿树、小禾、团团的顺序分摊。阿树能看到 11 笔，小禾看不到其中一笔个人花费。日元约定汇率为 0.0485，美元没有约定汇率。一笔已转记录随即撤销，方便从与前端示例相同的余额开始联调。已有的 B1 示例不会补写这些账。为看新版示例，可用新的空开发库执行迁移和种子命令。

第一次编辑某一天传 `If-Match: "0"`。新增日程按起始时刻插入，之后用移动接口改顺序。日程的预订关联由对应预订项决定。解除关联保留独立预订，移动后不再相邻的路段进入回收站。想一起恢复这些关系，在动态里撤回整组。单独恢复只恢复本次删除标识对应的那一条。

### 二进制与迁移

```sh
mkdir -p bin
go build -o bin/travelpaper ./cmd/travelpaper
./bin/travelpaper migrate up
./bin/travelpaper
```

迁移命令只需 `DATABASE_URL`。迁移文件按 `NNNN_name.up.sql`、`NNNN_name.down.sql` 成对连续编号，随二进制编译。新增迁移后重新构建。迁移在事务内串行执行，要求数据库历史与已嵌入的版本及名称相符。`make migrate` 应用所有待执行的版本，`make migrate-down` 回退最后一个版本，可能删除数据。不要用共享库试回退。成功时日志的 `versions` 按实际执行顺序列出迁移编号，空跑时为 `[]`。同一事务无法使用 `CREATE INDEX CONCURRENTLY`，不要在迁移文件中使用该语句。0001 只创建幂等表，运行器维护独立的版本表。

0002 建账号、会话、登录状态、旅书和改动记录的表。0003 新增登录和退出的幂等校验表，0004 让业务重试同时核对原成员标识。过期数据在启动时和此后每小时清理一次。书删除后保留 7 天，其他回收站内容保留 30 天，期限届满即无法恢复。清理不改写存活旅书的操作历史。

### 附件存储与清理

0010 增加附件分区和文件登记表。首次写入附件前，确定这个数据库所用的存储位置。服务、清理命令和所有实例应指向同一份存储。换盘、换桶或恢复备份时，暂停写入和清理，同时迁移数据库和文件，核对后再重启。只改配置不会复制旧文件。存在附件、历史操作、待确认引用或文件登记时，0010 拒绝回退。

- 本地默认在进程工作目录下创建 `.local/attachments`。Compose 的工作目录是 `/data`，默认保存在 `attachments` 持久卷。已有目录须为服务账号可读写的普通目录，权限 `0700`，文件系统须支持硬链接。容器使用 UID 和 GID 65532。目录不能与 `STATIC_DIR` 重叠。多实例需共享这个目录或使用同一个桶。
- S3 使用私有、未启用版本控制的专用桶。使用路径式寻址，允许按键读、写和删除。服务依赖 [PutObject 的 If-None-Match 条件](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html)避免覆盖已有文件。启用版本控制时，[DeleteObject 可能只添加删除标记](https://docs.aws.amazon.com/AmazonS3/latest/API/API_DeleteObject.html)，无法兑现文件清理期限。不要把桶或本地目录公开，也不要另设提前删除的生命周期策略。
- 上传的文件先以随机标识登记，再写入内容。数据库在同一旅书内对处理后的内容去重。回收站到期后，先清理过期记录，再检查有效引用、回收站和待确认改动。最后一个引用失效后才删文件。快照只保留引用。中断的上传登记保留一小时，删除失败的记录留待重试。

手动清理与启动时及此后每小时的任务共用同一个实现。只需载入 `DATABASE_URL` 和与服务一致的存储配置。用源码构建的二进制执行 `./bin/travelpaper cleanup`，或在 Compose 项目中执行 `docker compose run --rm backend cleanup`。成功日志的 `rows` 是直接清理的数据库行数，`objects` 是本次完成删除登记的文件数。命令失败返回非零，排除故障后可以重跑。

## 配置

| 变量 | 含义和限制 |
|---|---|
| `ENVIRONMENT` | 必填，`development`、`test`、`production` 三选一。 |
| `AUTH_MODE` | 必填，`nanako` 或 `dev`。`dev` 禁用于生产且只能监听回环 IP。 |
| `PUBLIC_URL` | 对外站点根地址，不带末尾斜杠、路径或查询参数。用于回调和邀请链接。`nanako` 必填。`dev` 默认取本地监听地址。 |
| `NANAKO_CLIENT_ID`、`NANAKO_CLIENT_SECRET` | `nanako` 必填，部署时注入。授权码流程只请求 `profile`，换取身份后不保存提供方令牌。 |
| `NANAKO_BASE_URL` | 默认 `https://api.nanako.org`。测试只用本机假的 OAuth 2.0 服务。 |
| `SESSION_SECRET` | 必填，去掉两端空白后的长度为 32–1024 字节。用随机值，勿提交。 |
| `DATABASE_URL` | 必填，完整的 PostgreSQL URL，须有主机和库名。示例的明文连接仅用于本机开发。 |
| `LISTEN_ADDR` | 默认为 `127.0.0.1:8080`，端口范围 1–65535。 |
| `LOG_LEVEL` | `debug`、`info`（默认）、`warn` 或 `error`，访问日志级别为 `info`。 |
| `STATIC_DIR` | 可选。指向可信的前端构建输出目录，必须含可读的普通文件 `index.html`。不要指向源码或含私密文件的目录。 |
| `ATTACHMENT_STORAGE` | 可选，默认 `local`，也支持 `s3`。本地模式下五个 S3 设置均留空。 |
| `ATTACHMENT_DIR` | 本地模式可选，默认 `.local/attachments`。容器自定义路径须在持久卷内。S3 模式留空。 |
| `S3_ENDPOINT` | S3 必填，服务根地址，示例 `https://objects.example.invalid`。无路径、查询和尾斜线。仅明确的回环 IP 可用 HTTP 测试。 |
| `S3_REGION`、`S3_BUCKET` | S3 必填，服务商指定的区域和已创建的私有桶名。 |
| `S3_ACCESS_KEY`、`S3_SECRET_KEY` | S3 必填，由部署平台注入专用的访问标识和密钥。不会读取机器上的默认配置。 |
| `POSTGRES_PASSWORD`、`POSTGRES_PORT`、`HTTP_PORT` | 本地 Compose 与示例配置使用，密码由初始化脚本生成，默认端口分别为 5432、8080。 |
| `TEST_DATABASE_URL` | 集成测试必填，示例使用本地开发库，账号需有创建 schema 的权限。仅使用测试或开发数据库。 |

SPA 仅在 GET 或 HEAD 找不到无扩展名的路径时回退到首页。静态服务保留 `/api`、`/auth`、`/oauth`、`/mcp`、`/.well-known` 及其子路径。默认请求体上限 1 MiB，写超时 30 秒。`Routes.HandleWithLimits` 和挂载原生处理器的 `Routes.HandleRaw` 可逐路由覆盖这两项。

## 检查

在 `backend/` 执行。竞态检测需要启用 cgo 并有 C 编译器。OpenAPI 工具使用 Node.js 22.13+ 和 npm 10+。首次运行需要访问 Go 与 npm 包源，漏洞检查需要访问 Go 漏洞库。

```sh
make tools
make vet
make lint
make vuln
make test
make openapi-lint
make test-integration
```

- `make tools` 把指定版本的 golangci-lint 和 govulncheck 装到 `backend/bin/`。单元测试带 `-race`，使用手写 fake，不连接数据库。
- `make test` 中的账本对照测试也需要 Node.js 22.13+，直接读取仓库内的前端算钱引擎与示例账本，逐项对比 Go 计算结果。无需安装前端依赖。
- `make openapi-lint` 用 Redocly 校验全量 OpenAPI 结构和参数、模型、请求及响应示例。Go 测试按 Markdown 清单核对操作和组合，编译 JSON Schema 并校验示例、默认值、错误和真实探针响应。Spectral 对已实现的操作执行，警告即失败。最后从全量文档生成临时 TypeScript 并严格编译。后续占位操作用 `501` 响应标记，另有清单测试约束它们。
- 集成测试需先载入环境并启动 PostgreSQL。每个测试创建和清理独立的随机 schema，使用 `-race`，不会回退到未指定的数据库。CI 还在一次性容器上执行 `make migrate`、`make migrate-down`、`make migrate`。

## 目录与接入

```text
cmd/travelpaper     装配服务、信号处理和迁移子命令
internal/config     启动配置校验
internal/diagnostic 结构化日志和可脱敏的步骤错误
internal/server     HTTP 路由、请求标识、统一错误、探针、静态文件
internal/core       三个入口共用的 Actor、Via 和领域错误
internal/web        HTTP 命令和版本、JSON、CSRF 校验
internal/session    从本地会话摘要读取账号
internal/members    同行人姓名、投影与历史写入校验
internal/changes    权限、命令调度、幂等、记录、撤回、确认、回收站
internal/store      pgx 连接池与迁移运行器
migrations          嵌入的 SQL
test                跨模块契约和接口清单测试
scripts             环境初始化与契约检查
```

后续入口共用 `internal/core` 和同一套业务规则。网页与只读页面由 `internal/server` 接入，AI 由 `internal/mcp` 接入。入口解析行动者后调用核心，所有旅书写入经 [`internal/changes` 的设计](docs/changes.md)到存储层，只读链接仅使用过滤后的读取接口。

HTTP 模块在装配时向 `server.New` 传注册函数，用 `Routes.Handle` 声明方法与路径。处理函数返回 `server.Result` 和错误，领域失败返回 `*core.Error`，由 HTTP 入口统一映射。处理请求时用 `server.Logger(req)`。冲突的 `Current` 必须是当前身份有权查看的投影。

B1 起的模块按[分工](../docs/prompts/backend/subagents.md)落在 `internal/` 下，身份用 `identity`，行程用 `itinerary`，账本用 `ledger`，历史用 `history`，授权用 `oauth`，附件用 `attachments`，旅书页面用 `book`。这些业务包随对应里程碑创建。

### 接入 HTTP 路由与诊断

普通 JSON 路由用 `Routes.Handle`。需要按方法调整策略时用 `HandleWithLimits`。下载或流式响应通过 `HandleRaw` 交给 `http.Handler`。两种入口都接收 `Limits{MaxBody, WriteTimeout}`，零值沿用 1 MiB 和 30 秒。负的写超时清除写截止时间，负的请求体限制在注册时拒绝。HEAD 默认沿用 GET 策略。已知长度的请求流式读取，未知长度按路由上限缓冲，业务写入前拒绝超限。

业务内部错误用 `diagnostic.At("itinerary", "load day", err)` 标注，两个名字均使用固定英文常量。原始处理器在写出响应前可调用 `server.WriteError`。已经发出部分内容时若处理器 panic，连接会中断，避免客户端把残缺文件当作完整下载。用响应的请求标识关联 `module`、`steps`、`error_type` 或 SQLSTATE。访问日志只用路由模板。改动组接入见 [写入设计](docs/changes.md)。
