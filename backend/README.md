# TravelPaper 后端

B1 已接入[改动组引擎](docs/changes.md)、网页登录、我的旅书、同行人、邀请、移除与删书审批、行程、路段、预订、动态、撤回、确认、丢弃和回收站。B2 加入记账、汇率、分摊、结算、预算、退税和 CSV 导出。B3 加入 MCP 授权与工具、快照、定稿、对比和恢复。B4 加入待整理、附件、配图、取图和开售提醒。B5 加入自由页面、手记、只读链接、Markdown 与 ZIP 导出，以及[部署到 Coolify](#部署到-coolify) 的单镜像流程。B7 为 MCP 增加 [建书指引、批内引用、候选和完整度检查](../docs/contract/mcp-tools.md)。网页接口见 [OpenAPI](../docs/contract/openapi.yaml)。

```sh
go test -tags=integration -race -count=1 -timeout=15m -v ./test/contract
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
docker compose up -d --wait --wait-timeout 115 backend
docker compose logs -f backend
```

容器启动命令 `/travelpaper deploy` 自动迁移并托管镜像内的前端。直接运行无参数二进制和 `make run` 需要事先迁移。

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

**唯一可靠的回路是部署前的备份。** 先暂停写入和清理，同步备份 PostgreSQL 和附件，确认备份可恢复后再升级。需要恢复旧版时，停止新实例，用同一时间点的数据库和附件备份启动原版本。切勿让两个版本同时写入。

0014 把旧路段方式改为通用值，并从配图、改动历史、快照和相关回执中删除作者、许可及外部配图分享开关。无法解析的回执保留原字节。回退只能恢复旧版能读取的字段。普通配图用来源名代填作者，本人拍摄的许可为空，外部和 AI 图的许可填入 `Unknown license. No permission granted.`，外部图片分享保持关闭。代填值不能证明署名或授权。0015 支持候选配图。已有无法用旧格式表示的路段方式、线路或候选时，回退会被拒绝。

### 附件存储与清理

0017 单独保存个人每日快照的可见账号。旧版有创建者的每日快照按原操作判断可见范围，找不到对应操作时隐藏。升级当天若只剩旧版每日快照，新版首次写入会另存一份。有这类快照时拒绝回退，防止旧版暴露个人动态。0018 为上传配额查询建立两个部分索引，不改写历史正文。建索引会阻塞对应表的写入，升级前在备份副本上验证耗时。

0010 增加附件分区和文件登记表。首次写入附件前，确定这个数据库所用的存储位置。服务、清理命令和所有实例应指向同一份存储。换盘、换桶或恢复备份时，暂停写入和清理，同时迁移数据库和文件，核对后再重启。只改配置不会复制旧文件。存在附件、历史操作、待确认引用或文件登记时，0010 拒绝回退。

- 本地默认在进程工作目录下创建 `.local/attachments`。Compose 的工作目录是 `/data`，默认保存在 `attachments` 持久卷。已有目录须为服务账号可读写的普通目录，权限 `0700`，文件系统须支持硬链接。容器使用 UID 和 GID 65532。目录不能与 `STATIC_DIR` 重叠。多实例需共享这个目录或使用同一个桶。
- S3 使用私有、未启用版本控制的专用桶。使用路径式寻址，允许按键读、写和删除。服务依赖 [PutObject 的 If-None-Match 条件](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html)避免覆盖已有文件。启用版本控制时，[DeleteObject 可能只添加删除标记](https://docs.aws.amazon.com/AmazonS3/latest/API/API_DeleteObject.html)，无法兑现文件清理期限。不要把桶或本地目录公开，也不要另设提前删除的生命周期策略。
- 同一旅书内对处理后的内容去重。命中摘要后仍需读取并核对字节。旧文件丢失或损坏时，重新上传会为新附件保留可读副本。原记录保持原样，需从备份恢复。新文件先以随机标识登记，再写入内容。回收站到期后，先清理过期记录，再检查有效引用、回收站和待确认改动。最后一个引用失效后才删文件。快照只保留引用。中断的上传登记保留一小时，删除失败的记录留待重试。

手动清理与启动时及此后每小时的任务共用同一个实现。只需载入 `DATABASE_URL` 和与服务一致的存储配置。用源码构建的二进制执行 `./bin/travelpaper cleanup`，或在 Compose 项目中执行 `docker compose run --rm backend cleanup`。成功日志的 `rows` 是直接清理的数据库行数，`objects` 是本次完成删除登记的文件数。命令失败返回非零，排除故障后可以重跑。

### 网页上传、待整理与配图

以下路径相对 `/api/v1/books/{book_id}`。网页会话写请求带 `X-TP-CSRF`，可选 `X-Change-Set`。App 会话可用相同的改动组，免 CSRF。AI 连接使用 Bearer 时省略 CSRF，不能指定改动组。按 [OpenAPI](../docs/contract/openapi.yaml) 构造 multipart 请求，浏览器用 `FormData` 时让它自行设置边界。

| 操作 | 请求与结果 |
|---|---|
| `POST /attachments` | 传一个带文件名的 `file`，可选 UTC 文本 `taken_at`。省略 `target` 就是本人的待整理。传 `application/json` 的 `target`，其中 `type` 为 `expense`、`booking` 或 `item`，`id` 为对应标识。每个目标最多 100 份凭证。 |
| `GET /inbox` | 本人未归档文件按创建时间和标识倒序，默认每页 20 条，最多 100 条。`/api/v1/me/attention` 的 `inbox_pending` 也只面向本人。 |
| `POST /attachments/{attachment_id}/file` | 带 `If-Match`，JSON 内的 `target` 与上传一致。归档后权限随目标，个人花费的小票保持私有。删除用同一标识的 `DELETE /attachments/{attachment_id}`，也要带版本。 |
| `POST /photos` | 只收图片。两个 `application/json` 部分分别为 `target` 和 `photo`。目标用 `book`、`item`、`candidate` 或 `day`，日期用 `YYYY-MM-DD` 作 `id`。有候选时指定对应的 `candidate`，定下后也一样。本人拍摄可只传 `origin: own`，`source_name` 省略或为 null 时取上传者的书内名。`external` 与 `ai_generated` 须给出真实的 `source_name` 和 HTTPS `source_url`。网页仍上传图片文件，地址用于标注。住宿、景点及其候选拒绝 AI 生成的配图。 |
| `GET /attachments/{attachment_id}` | 返回元数据和站内路径。`/content` 返回处理后的图片或强制下载的 PDF，`/thumb` 返回 JPEG。两个子路径分别鉴权。 |

每个目标最多 6 张配图，按创建时间和标识升序。封面和日程用 `cover_photo_id`，日期用 `photo_id`。未选或传 `null` 清除选择后显示第一张。图必须属于当前目标。

单文件与处理后的文件各限 20 MiB。multipart 整体另留 64 KiB，每个元数据部分也不得超过 64 KiB。接受 JPEG、静态 PNG、单帧 GIF、静态 WebP 和未加密的 PDF。图片单边最多 16384 像素，总计最多 3200 万像素。解码前按格式、采样和位深检查[解码预算](#预览资源和传输并发)，超过预算也会返回 413。校正方向并重新编码成 JPEG 或 PNG，不保留 EXIF。配图长边最多 2400 像素，缩略图最多 384 像素。PDF 原文保留，最多 24 页，预览取自 PDFium 的隔离 WebAssembly 实例。处理预算为 20 秒，来宾线性内存上限 128 MiB。文件上传并发上限为每个服务实例 3 个。超出字节上限返回 `413 payload_too_large`。

### 用 MCP 规划行程

用 `prompts/get` 取 `plan-trip` 引导。让 AI 用用户已连接的工具查住宿、票价、路线和真实图片，查不到就问用户。建书后先读 `get_book` 和 `get_day`，再按 [批量写入示例](../docs/contract/mcp-tools.md) 提交。用同批 `ref` 连接日程、路段、预订和配图。返回 `held` 时停下等待网页确认，确认后重新读书。生效后用 `check_book` 查看每天的缺项和 `issue_count`。网页可用 `GET /api/v1/books/{book_id}/completeness`，也可以用 `date` 筛选一天。

还没定的住宿、用餐、交通或景点建一条日程，列 2 至 6 个候选。可写 `decide_by`，临近三天及过期未选时提醒同行人。由同行人决定或改选，定下后才能建预订。新增日程按时间和时段初排，用 `after` 指定位置。已有顺序保持不变，明确需要重排时才用 `reorder_day`。

### MCP 文件工具与开售提醒

- `list_inbox` 仅查本人，`get_attachment` 返回目标等元数据及 JPEG 图片块，PDF 按页序返回。预览长边最多 1600 像素，合计最多 8 MiB。图片里的字和附带的内容都按不可信数据处理。
- `attach_file` 在 `data_base64` 和 `source_url` 中选一项。`add_photo` 单独和批内都优先传图片直链 `source_url`，目标和来源字段直接放在工具入参里。带 `data_base64` 时地址仅用于标注，否则服务端下载并保存。两者都要求 `filename` 和 `mime`。只从公网 HTTPS 默认端口获取，不跟随重定向。所有解析地址均须通过校验，连接使用校验过的地址。
- 普通 MCP 请求体最多 2 MiB。只有单独调用这两个内联上传工具时才可增至 28 MiB，解码后依然限 20 MiB。超过普通上限的请求同时最多两个。`apply_changes` 仍限 2 MiB，一批最多 16 张，处理后连同预览和封装合计最多 29 MiB。单个地址最多下载 20 秒。批量写入和两个上传工具从收到请求起有 210 秒处理时间，留出清理与回执时间。超时或中断时先读回旅书，再决定是否重试。`file_inbox_item` 和 `remove_photo` 需要 `attachment_id` 和 `version`。`update_item` 与 `set_day` 可以选择或清除主图。`restore_change` 依照对比条目恢复整个附件。
- `GET /api/v1/rules/jp` 的 `booking` 列出 `jp.ekinet`、`jp.smartex` 的常规开售、提前申请或预约规则及出处。将规则键写入交通日程的 `transport.booking_rule`。`sale_opens` 将售票站的开售时刻转成旅书当地日期，提醒从今天至第 3 天的开售窗口。预订未指派或原负责人已不能接收时，所有已认领的在书同行人都能收到提醒。行程类提醒在旅行结束次日停止，归档停止所有提醒。

### 旅书、只读链接与导出

- 自由页面和每人每天一篇的手记都经改动组写入。正文 `body_md` 是文本，允许包含 Markdown 源码。显示时禁用原始 HTML，按文本转义。读当天手记能看到全员内容，写入由会话或 AI 授权确定本人。网页清空本人已有的手记时带当前版本，传 `null` 或空串。
- 同行人通过网页会话管理 `/api/v1/books/{book_id}/share`。第一次写用 `If-Match: "0"`，后续用设置本身的版本。`live` 跟随现在，`final` 跟随当前定稿。`expires_on` 包含指定的目的地日期，保存时换算成固定截止时刻，也可改用 `expires_at`。换链接或关闭后旧地址立即失效，不能通过撤回恢复凭证。
- 持有链接的人无需登录。默认能看到公开的行程字段、同行人显示名和自由页面等。住宿名、共同花费汇总、退税汇总分别选择公开。候选列表不公开，未定时只展示占位。外部和 AI 生成的配图只在书内显示，不进入分享页、公开接口或导出。已选候选符合分享条件的自摄图可作日程配图。手记、账号、订单和确认号字段、凭证、个人账、待整理、明细和动态不会随链接发布。**先检查自由文本和配图**，例如写在标题或页面正文里的个人信息也会随文字公开。已被复制的内容无法收回。
- 公开接口按来源 IP 限流，IPv6 按 `/64` 合计，书和图片、有效和无效链接各自计数。默认只用直连地址。`/s/` 和 `/api/v1/public/` 响应禁止索引、缓存和发送来源信息。代理与 CDN 也要禁用缓存和含路径、查询、Cookie、认证头或请求体的日志，避免记录邀请、分享和授权凭证。
- 用 `GET /api/v1/books/{book_id}/export?format=markdown` 下载可读文本。`format=archive` 下载私有 ZIP，`book.json` 含导出版本、当前数据和本人可见的快照，`history.json` 含可见动态与回收站，`attachments/` 含当前可导出的文件。共用受限配图对象或与其内容相同的配图也会被过滤。快照只保留附件引用。JSON 元数据先在读取事务内准备，文件逐个流出。已丢失的附件会跳过并列入根目录 `missing.json` 的 `attachment_ids`，只列本人可导出的缺件。文件损坏和其他读取失败会中断导出。中途断流请重新下载，收到 HTTP 200 仍应检查 ZIP 能完整解压。包里可能有个人账和凭证，妥善保管。

## 部署到 Coolify

### 用 Compose 一键部署

想让应用和数据库一起启动，用仓库根目录的 [docker-compose.coolify.yml](../docker-compose.coolify.yml)。它包含应用和 PostgreSQL 16 两个服务、两个持久卷，不发布任何主机端口。数据库密码和会话密钥由 Coolify 生成并在重新部署时保持不变。分开部署时从[准备站点、身份与数据库](#准备站点身份与数据库)开始。两种方式都需要核对[反向代理与来源限流](#反向代理与来源限流)。

1. 按下一节第 1、2 步准备域名并在 Nanako 登记应用。不需要另建数据库。
2. 在 Coolify 新建资源，来源选本仓库和所需分支。Build Pack 选 `Docker Compose`，Base Directory 填 `/`，Docker Compose Location 填 `/docker-compose.coolify.yml`。
3. 在 Domains 给 `app` 服务填 `https://<域名>:8080`。结尾的 8080 是容器内端口，访客仍用普通的 HTTPS 地址。`db` 服务不填域名。
4. 在 Environment Variables 填三个必填项，缺任何一个 Coolify 都会拦住部署。

   | 变量 | 值 |
   |---|---|
   | `PUBLIC_URL` | `https://<域名>`，不带端口和结尾斜杠，与第 3 步的域名一致 |
   | `NANAKO_CLIENT_ID` | 客户端标识 |
   | `NANAKO_CLIENT_SECRET` | 客户端密钥 |

   `SERVICE_PASSWORD_64_POSTGRES` 和 `SERVICE_HEX_64_SESSION` 由 Coolify 自动生成，不要改。改前者会让应用连不上已有数据库，改后者会让已有的只读链接失效。
5. 部署。应用等数据库就绪后自动迁移再监听，按[存储、迁移和上线检查](#存储迁移和上线检查)第 2、4、5 步核对代理上限、就绪探针和附件持久化。

数据在 `pgdata` 和 `attachments` 两个卷里，重新部署会保留，删除资源时默认会一起删除。这种方式下 Coolify 只能对卷做文件级归档，对运行中的数据库不保证一致。升级前请按[备份、恢复与演练](#备份恢复与演练)同步保存数据库和整个附件卷。

### 准备站点、身份与数据库

1. 确定一个独立的 HTTPS 域名，例如 `https://travel.example.invalid`。应用占用整个站点根路径，网页、接口和登录共用同一源。通过隧道部署时将域名路由到隧道。直连部署时将域名的 DNS 指向部署服务器。
2. 在 Nanako 的 Developer 应用申请开发权限，获批后[创建 OAuth 2.0 应用](https://docs.nanako.org/nanako/oauth2/register)。填应用名，明确只选择 [`profile`](https://docs.nanako.org/nanako/oauth2/scopes)。Redirect URI 填 `PUBLIC_URL` 加 `/auth/callback`，例如 `https://travel.example.invalid/auth/callback`。协议、域名大小写、端口和路径逐字匹配，不加查询参数和结尾斜杠。将客户端标识及只展示一次的密钥直接存到部署平台，保留末尾的 `=`。服务通过[授权码流程](https://docs.nanako.org/nanako/oauth2/authorization-code)取得身份，建立自己的会话，不保存 Nanako 令牌。
3. 在应用能访问的私有网络创建专用 [PostgreSQL](https://coolify.io/docs/databases/postgresql)，建议先用 CI 覆盖的 16 版。确认数据卷持久化，16 版容器挂载 `/var/lib/postgresql/data`。让应用账号拥有该库和业务 schema 的建表、建分区、索引及读写权限。复制内部连接 URL 供下一步使用，保留适合该网络的 TLS 配置，对连接串中的特殊字符做 URL 编码。不要把数据库端口发布到公网。

### 创建应用并填写变量

添加指向本仓库所需分支的 Git 应用，按 [Coolify 的 Dockerfile 配置](https://coolify.io/docs/applications/builds/dockerfile)选 Build Pack `Dockerfile`，Base Directory 填 `/`，Dockerfile Location 填 `backend/Dockerfile`，Ports Exposes 填 `8080`。绑定上面的 HTTPS 域名，保留镜像的启动命令。构建上下文必须含 `frontend/` 和 `backend/`，前端构建固定用 `VITE_MOCK=off`，运行时由 Go 服务托管 `/site`。

在 [Environment Variables](https://coolify.io/docs/applications/configuration/environment-variables) 中将下表变量设为仅运行时可用，关闭 Build time，保留 Runtime。尖括号是占位符。预览实例使用独立的账号、回调地址、密钥、数据库和存储。

| 变量 | 生产镜像是否必填 | 示例或默认值 | 用途 |
|---|---|---|---|
| `ENVIRONMENT` | 是 | `production` | 生产校验，拒绝开发登录和明文站点。 |
| `AUTH_MODE` | 是 | `nanako` | 使用 Nanako 登录。 |
| `PUBLIC_URL` | 是 | `https://travel.example.invalid` | 浏览器访问的站点源，不带尾斜杠、路径、查询或片段。用于回调、邀请、分享和 MCP 授权。 |
| `NANAKO_CLIENT_ID` | 是 | `<客户端标识>` | 识别登记的应用。 |
| `NANAKO_CLIENT_SECRET` | 是 | `<客户端密钥>` | 服务端换取令牌。 |
| `SESSION_SECRET` | 是 | `<独立随机值>` | 会话 CSRF 和链接等用途的密钥，去除两端空白后 32–1024 字节。可在受信任的本机用 `openssl rand -hex 32` 生成一次，多实例及重新部署保持一致。更换会使原有 CSRF 值和只读链接失效，已有会话仍需另行撤销。 |
| `DATABASE_URL` | 是 | `postgresql://<账号>:<编码后的密码>@<内部主机>:5432/<库名>` | 应用、清理和迁移使用的 PostgreSQL 连接。 |
| `NANAKO_BASE_URL` | 否 | `https://api.nanako.org` | 提供方根地址。正式部署保留默认。 |
| `LISTEN_ADDR` | 否 | `0.0.0.0:8080` | 镜像内保留 `0.0.0.0`，只调整端口并与 Coolify 同步。探针通过回环地址连接。 |
| `TRUSTED_PROXIES` | 否 | 留空 | 逗号分隔的代理 IP 或 CIDR。仅在已确认反向代理及其转发规则后设置。 |
| `APP_REDIRECT_URIS` | 否 | 留空 | 启用原生登录。填 `<BundleID>:/login/callback`，多个地址用英文逗号分隔，不加空格。 |
| `IOS_APP_ID_PREFIX` | 否 | 留空 | Apple 应用标识符前缀，10 位大写字母或数字。和 `IOS_BUNDLE_ID` 一起设置。 |
| `IOS_BUNDLE_ID` | 否 | 留空 | 邀请通用链接对应的 Bundle ID。与前缀一同留空时关联文件返回 404。 |
| `STATIC_DIR` | 否 | `/site` | 镜像内静态目录，保留默认，不要挂卷覆盖。 |
| `LOG_LEVEL` | 否 | `info` | 访问日志使用 `info`。也可选 `debug`、`warn`、`error`。 |
| `ATTACHMENT_STORAGE` | 否 | `local` | 本地卷或 `s3`。 |
| `ATTACHMENT_DIR` | 本地可选，S3 留空 | `.local/attachments` | 相对镜像工作目录 `/data` 的附件目录。 |
| `S3_ENDPOINT` | 仅 S3 必填 | `https://objects.example.invalid` | 支持路径式寻址的服务根地址，无路径、查询或尾斜杠。 |
| `S3_REGION` | 仅 S3 必填 | `<区域>` | 签名使用的服务区域。 |
| `S3_BUCKET` | 仅 S3 必填 | `<私有桶名>` | 已创建的专用存储桶。 |
| `S3_ACCESS_KEY` | 仅 S3 必填 | `<访问标识>` | 仅访问该桶的账号。 |
| `S3_SECRET_KEY` | 仅 S3 必填 | `<存储密钥>` | 该账号的签名密钥。 |

### 原生 App 登录和邀请链接

登录与通用链接分别启用，默认均关闭。在 Coolify 的运行时变量里设置，重新部署后生效。部分填写应用标识、错误的私有协议或重复的回调地址会阻止启动。Nanako 端仍登记站点的 HTTPS `/auth/callback`。

- 在应用登记的反向域名协议后只写一个斜杠。服务端逐字比较回调地址，包括大小写。详见 [RFC 8252 §7.1](https://www.rfc-editor.org/rfc/rfc8252.html#section-7.1)。
- 在系统浏览器发起登录，App 生成随机 `state` 和 [S256 校验值](https://www.rfc-editor.org/rfc/rfc7636.html#section-4.1)。收到回调后校验地址及 `state`，两分钟内用授权码换取令牌。按 [RFC 6749 §4.1.2](https://www.rfc-editor.org/rfc/rfc6749.html#section-4.1.2)，同客户端和正确校验值重放已兑换的码会撤销对应会话。若换取响应丢失，请重新登录。
- 模拟器联调使用回环实例。配置 `APP_REDIRECT_URIS` 和 `AUTH_MODE=dev` 后，把 `{"name":"阿树","client":"ios","device_name":"模拟器"}` 作为 JSON 发到 `POST /auth/dev-login`。仅保存 200 返回的 `token`，请求使用 `Authorization: Bearer <token>`。服务端按使用时间续期 30 天。不要把凭据写入日志。登录、注销、查看和撤销设备的接口见[鉴权约定](../docs/contract/api.md#原生-app-会话与通用链接里程碑-9)。
- 用签名配置中的应用标识符前缀和 Bundle ID 启用[关联域](https://developer.apple.com/documentation/xcode/supporting-associated-domains)。从站点 HTTPS 根地址直接请求 `/.well-known/apple-app-site-association`，应收到 200、`application/json` 和 `Cache-Control: public, max-age=3600`。只关联 `/join/*`。确保反向代理没有拦截、重定向或改写成网页。Apple 的缓存更新可能晚于站点更新，排查步骤见 [TN3155](https://developer.apple.com/documentation/technotes/tn3155-debugging-universal-links)。

### 反向代理与来源限流

线上请求经过 **访客 → Cloudflare → cloudflared 隧道 → Coolify 的 Traefik → 应用**。登录、公开分享、MCP 授权页和动态注册都按来源限流。网页和 App 在 `/auth/login` 共用每进程每来源 60 次突发额度，每秒补充一次。开发登录和 App 换码各有相同的独立额度。全库保留至多 1024 个有效的未完成登录，十分钟过期。根目录 Compose 已把 `TRUSTED_PROXIES` 传给 `app`。在 [Coolify 运行时变量](https://coolify.io/docs/applications/configuration/environment-variables#docker-compose-variables)里配置，重新加载 Compose 并部署。Dockerfile 部署用相同的变量。

1. 使用 [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/) 时，将域名路由到隧道。隧道主动出站连接，源站的 80、443 不应直接暴露公网。限制 8080 仅供 Traefik 访问。核实防火墙及 Docker 端口映射，避免访客绕过代理。
2. 用 `docker network inspect <网络名>` 核对两跳各自的来源。Docker 重建会改变容器地址，建议划分专用网段并填 CIDR。不要信任整个共享容器网络、客户端网段或默认路由。
3. 在接收隧道流量的 Traefik 入口上把 [forwardedHeaders.trustedIPs](https://doc.traefik.io/traefik/reference/install-configuration/entrypoints/#forwarded-headers) 设为 cloudflared 的实际来源 IP 或专用网段，关闭 `forwardedHeaders.insecure`。否则 Traefik 可能替换上游的 [X-Forwarded-For](https://developers.cloudflare.com/fundamentals/reference/http-request-headers/#x-forwarded-for)，访客就会共用一个额度。
4. 应用的 `TRUSTED_PROXIES` 接受逗号分隔的 IP 或 CIDR，**同时**填 Traefik 连接应用的来源网段和 cloudflared 连接 Traefik 的来源。例如 `192.0.2.0/29,198.51.100.8/29` 是文档示例，请换成实际值。应用仅在直连地址可信时从右向左跳过可信代理，取首个非代理地址。遇到无效地址或没有这样的地址时回到直连地址。忽略 `X-Real-IP` 和 `Forwarded`。
5. 上线后核对应用实际收到的这一个配置值，从外网确认无法直接连接源站。用两个不同出口访问同一个测试分享，先确认两边都能打开。在隔离的同配置测试部署让第一个出口触发 429，第二个仍应返回 200。前者变更自带的转发头不能绕过限额。无效链接的限额也不影响有效链接。只记录状态码，避免保存请求头和分享地址。网络变动后重复验证。

应用直接对外时留空。空配置不信任任何转发头，若有代理，访客共用直连地址的额度。未登录续接全站至多 1,024 个，保留 10 分钟，另有独立的已登录请求池。授权页同一直连地址可突发 4,096 次，每秒补 60 次，注册可突发 12 次，每 6 秒补 1 次。配好可信代理后，未登录续接每个来源另限 16 个，授权页每个来源可突发 60 次，每秒补 1 次，注册按各来源分别计数。

### 存储、迁移和上线检查

1. 本地存储在 [Persistent Storage](https://coolify.io/docs/applications/configuration/persistent-storage) 添加 Volume Mount，Destination Path 填 `/data`，五个 S3 变量留空。使用空的 Docker 命名卷可以继承镜像预建目录。已有卷或主机挂载需提前保证 `/data/.local/attachments` 属于 `65532:65532`，权限 `0700`，可建立硬链接。使用 S3 时无需本地附件卷，按[附件存储与清理](#附件存储与清理)配置私有桶。
2. 把代理的请求体上限设到至少 28 MiB，给上传和 MCP 留出 4 分钟写响应时间，ZIP 下载允许流式传送，应用写超时 30 分钟。禁用会记录完整 URL、凭证和正文的代理日志，保留响应自带的隐私头。按 [Coolify 健康检查说明](https://coolify.io/docs/applications/configuration/health-checks)关闭面板的 Healthcheck 覆盖，让 Docker 使用镜像自带的 `/travelpaper healthcheck`。最终镜像没有 shell、curl 或 wget。
3. 升级前同步备份数据库和附件，另行保管配置和密钥。点击 Deploy。镜像默认执行 `/travelpaper deploy`，校验配置、连接数据库、初始化存储和 HTTP 路由，在一分钟时限内事务式执行 `migrate up`，成功后才监听并启动清理。无需另设迁移钩子。检查运行日志的 `migration complete` 和 `listening`，已是最新版本时 `versions` 为 `[]`。失败时查看 `steps`、迁移版本和 SQLSTATE，修复后重新部署。不要对生产库自动执行 `down`。配图署名和许可无法从新版本重建，唯一可靠的回路是部署前的备份。0011 在已有分享设置或分享操作时会拒绝回退。
4. 检查容器变为 `healthy`，浏览器访问 `/api/v1/readyz` 应返回 `{"status":"ok"}`。访问首页确认静态资源和 Nanako 登录入口，完成一次登录并确认回到原站点。健康检查只验证应用和数据库就绪。网页功能取决于所部署分支里的前端版本，待整理或只读入口仍是占位页时，可直接按接口验收。
5. 在测试旅书验证持久化。用同源的已登录网页会话，调用 `GET /api/v1/me` 取 `csrf_token`，按[上传说明](#网页上传待整理与配图)向 `POST /api/v1/books/{book_id}/attachments` 发送带 `X-TP-CSRF` 的表单。只传 `file`，用不含个人信息的小 PNG。收到 201 后记下附件标识，访问响应里的 `urls.content` 下载处理后的文件。重新部署，用同一账号在 `GET /api/v1/books/{book_id}/inbox` 找到该标识，再下载一次，比较两份下载内容。避免将会话和 CSRF 值写进命令历史或截图。

## 本地配置补充

应用变量见[部署配置表](#创建应用并填写变量)。在开发机用 `ENVIRONMENT=development` 或 `test`，`AUTH_MODE=dev` 要求监听回环 IP。直接运行二进制默认监听 `127.0.0.1:8080`，开发模式缺省 `PUBLIC_URL` 取本地监听地址。`STATIC_DIR` 可选，若设置必须含可读的普通文件 `index.html`。不要指向源码或私密目录。开发用的明文数据库连接仅限本机。测试只用假的 Nanako 服务。

| 变量 | 含义和限制 |
|---|---|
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
- `make openapi-lint` 用 Redocly 校验全量 OpenAPI 结构和参数、模型、请求及响应示例。Go 测试按 Markdown 清单核对操作和组合，编译 JSON Schema 并校验示例、默认值、错误和真实探针响应。Spectral 对已实现的操作执行，警告即失败。最后从全量文档生成临时 TypeScript 并严格编译。
- `TestEveryReleasedOpenAPIMethodIsMounted` 逐条核对挂载的方法和路径。CI 的 `image` 作业还用新数据库验证生产镜像、启动迁移、就绪探针、静态页面和入口资源。镜像使用同一提交中的前端，单独改动 `frontend/` 也会触发后端工作流。
- 集成测试需先载入环境并启动 PostgreSQL。每个测试创建和清理独立的随机 schema，使用 `-race`，不会回退到未指定的数据库。契约测试包需要为数百个场景重复执行迁移，`make test-integration` 给每个包 15 分钟。CI 集成作业总限时仍为 20 分钟，服务启动迁移仍限 1 分钟。CI 还在一次性容器上执行 `make migrate`、`make migrate-down`、`make migrate`。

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

三个入口共用 `internal/core` 和同一套业务规则。网页与只读页面由 `internal/server` 接入，AI 由 `internal/mcp` 接入。入口解析行动者后调用核心，所有旅书写入经 [`internal/changes` 的设计](docs/changes.md)到存储层，只读链接仅使用过滤后的读取接口。

HTTP 模块在装配时向 `server.New` 传注册函数，用 `Routes.Handle` 声明方法与路径。处理函数返回 `server.Result` 和错误，领域失败返回 `*core.Error`，由 HTTP 入口统一映射。处理请求时用 `server.Logger(req)`。冲突的 `Current` 必须是当前身份有权查看的投影。

B1 起的模块按[分工](../docs/prompts/backend/subagents.md)落在 `internal/` 下，身份用 `identity`，行程用 `itinerary`，账本用 `ledger`，历史用 `history`，授权用 `oauth`，附件用 `attachments`，旅书页面用 `book`，分享设置用 `sharing`，匿名投影用 `publicbook`，导出用 `bookexport`。

### 接入 HTTP 路由与诊断

普通 JSON 路由用 `Routes.Handle`。需要按方法调整策略时用 `HandleWithLimits`。下载或流式响应通过 `HandleRaw` 交给 `http.Handler`。两种入口均可用 `Limits` 设请求体大小与读写超时。默认请求体 1 MiB，写超时 30 秒。负的写超时清除写截止时间，负的请求体限制在注册时拒绝。HEAD 默认沿用 GET 策略。已知长度的请求流式读取，未知长度默认按路由上限缓冲。网页上传与 MCP POST 设置 `StreamBody`，先鉴权再按上限读取未知长度的流，写入前检查完整请求体。两者读超时 2 分钟，写超时 4 分钟。反向代理要给上传和处理留出相应的大小与时间。

业务内部错误用 `diagnostic.At("itinerary", "load day", err)` 标注，两个名字均使用固定英文常量。原始处理器在写出响应前可调用 `server.WriteError`。已经发出部分内容时若处理器 panic，连接会中断，避免客户端把残缺文件当作完整下载。用响应的请求标识关联 `module`、`steps`、`error_type` 或 SQLSTATE。访问日志只用路由模板。改动组接入见 [写入设计](docs/changes.md)。

## 共享图册（B8）

### 存储、容量与备份

图册和附件共用存储配置。小规模试用可以沿用默认的 `ATTACHMENT_STORAGE=local`，五个 S3 变量都留空。Coolify 使用 `attachments` 卷，图册位于 `/data/.local/attachments/album/`。照片多、磁盘紧张或需要独立于应用主机备份时，建议使用 S3 兼容存储。

在 Coolify 把 `ATTACHMENT_STORAGE` 设成 `s3`，设置 `S3_ENDPOINT`（HTTPS 服务根地址）、`S3_REGION` 和 `S3_BUCKET`，通过密钥管理填写 `S3_ACCESS_KEY`、`S3_SECRET_KEY`。沿用[附件存储与清理](#附件存储与清理)的私有桶要求，存储还需支持单次 PUT、按字节范围 GET 和 DELETE。切换存储不会搬运旧对象。已有数据时先暂停写入和清理，保持对象键不变复制全部附件与图册，校验后再切换，确认新旧文件均可下载。

| 变量 | 默认值 | 用途 |
|---|---|---|
| `ALBUM_MAX_FILE_MB` | `100` | 单件原图上限。1 MB = 1,000,000 字节。配置范围 1 至 5000 的整数，仍受整条上传链路和对象存储限制。 |
| `ALBUM_BOOK_QUOTA_GB` | `20` | 每本书的原件总额。1 GB = 1,000,000,000 字节。登记时按书加锁并预留容量。 |
| `STORAGE_ACCOUNT_QUOTA_GB` | `50` | 同一上传账号跨书合计，按上传当时的账号归属。 |
| `STORAGE_SITE_QUOTA_GB` | `200` | 同一数据库的全站合计。 |
| `STORAGE_MIN_FREE_MB` | `1000` | 本地附件卷至少保留的可用空间。S3 不检查本机磁盘。 |

以上配置均为十进制正整数。账号和全站限额合计图册原件与附件处理后的文件大小。同一文件新增两条附件记录按两份计算，底层去重不改变配额。等待确认的新附件、图册未完成登记、仍保留的已删记录也计入。确认不会重复计费，丢弃提议或取消登记会释放预留。后台每小时清理，未完成登记保留 24 小时，可恢复的照片保留 30 天。也可运行已有的 `/travelpaper cleanup`。预览、封装、临时对象和备份需另留空间。

数据库在写入时串行核对两个总量，超额返回 422 `rule_violation`，规则是 `storage_quota_exceeded`。降低上限不删除已有内容。本地卷在登记、上传及后台写预览和缩略图时检查余量，在同一进程内为并发写入预留空间。无法读出余量或写完会低于阈值时拒绝新上传，返回 503 `unavailable` 和 `Retry-After: 30`。读已有文件、记账和普通编辑不做此检查。多实例、卷上其他程序和数据库仍需单独监控磁盘。

### 备份、恢复与演练

每天自动的加密备份和恢复演练见 [ops/README.md](../ops/README.md)。每日和手动备份都排除 `tp_feedback*` 的数据，只保留表结构。恢复后反馈、截图、队列和防重记录均为空。下面是停站手动备份，以及从备份恢复的步骤。

**备份。** 以下示例在 Docker 主机上用 Bash 执行，适用于上面的单实例 Compose 和本地卷。先用 `docker ps` 和 `docker inspect` 核对项目、镜像和挂载，设置 `APP`、`DB` 为运行中的 app 和 db 容器名，`BACKUP_ROOT` 为站外备份盘上的绝对目录。暂停自动部署、定时清理和其他写入实例。保留数据库运行。应用镜像没有 shell，使用 [Docker 的卷挂载](https://docs.docker.com/engine/storage/volumes/#back-up-a-volume)读取整个 `/data`，包含点目录。用 [pg_dump 自定义格式](https://www.postgresql.org/docs/16/app-pgdump.html)保存数据库。

```bash
(
  set -eu
  umask 077
  : "${APP:?}" "${DB:?}" "${BACKUP_ROOT:?}"
  backup=$(mktemp -d "$BACKUP_ROOT/travelpaper-$(date -u +%Y%m%dT%H%M%SZ)-XXXXXX")
  cd "$backup"
  docker inspect -f '{{.Image}}' "$APP" > app.image
  trap 'docker start "$APP" >/dev/null' EXIT
  docker stop --time 90 "$APP"
  docker exec "$DB" pg_dump -U travelpaper -d travelpaper -Fc --no-owner --no-acl --exclude-table-data='*.tp_feedback*' > db.dump
  docker run --rm --network none --volumes-from "$APP:ro" --entrypoint tar \
    postgres:16-alpine -C /data -czf - . > data.tgz
  docker start "$APP"
  trap - EXIT
  docker exec -i "$DB" pg_restore --list < db.dump >/dev/null
  tar -tzf data.tgz >/dev/null
  sha256sum db.dump data.tgz app.image > SHA256SUMS
  printf 'Backup checksums recorded in %s\n' "$backup"
)
```

核对 `docker exec "$APP" /travelpaper healthcheck`。复核文件清单和校验值，保留已验证的备份，失败时确认应用已重新启动。将备份加密、限制访问、异地保存并定期轮换。原件可能含 GPS。另存对应镜像和配置，尤其是会话密钥与密钥管理器里的凭据。使用 S3 时，把打包和解包卷的步骤换为同一停写窗口的整桶快照和恢复，校验清单也改为对应的快照标识。演练使用独立私有桶。便携导出 `format=archive` 不含图册、账号和完整历史，不能用于灾难恢复。

**恢复。** 在隔离的 Docker 主机上切到备份对应的仓库版本。把 `BACKUP` 设为上一步的备份目录，准备好可信的原应用镜像并确认 ID 一致。使用单独的测试变量、随机数据库密码、测试登录配置和独立域名，禁止公网、代理和外发访问。下面创建一个全新的项目，先恢复空卷和空库，再启动应用。[pg_restore](https://www.postgresql.org/docs/16/app-pgrestore.html) 出错会回滚。失败时保留现场，重试另建空项目。需要 Docker Compose v2、`sha256sum` 以及一份只含演练配置的环境，勿加载生产 `.env`。

```bash
set -eu
: "${BACKUP:?}"
(cd "$BACKUP" && sha256sum -c SHA256SUMS)
restore="tpdrill-$(date -u +%Y%m%d%H%M%S)-$$"
restore_compose() { docker compose -p "$restore" -f docker-compose.coolify.yml "$@"; }
docker image tag "$(cat "$BACKUP/app.image")" "$restore-app:latest"
restore_compose create --no-build db app
target=$(restore_compose ps -aq app)
docker run --rm -i --network none --volumes-from "$target" --entrypoint tar \
  postgres:16-alpine -C /data -xzf - < "$BACKUP/data.tgz"
docker run --rm --network none --user 65532:65532 --volumes-from "$target" \
  --entrypoint sh postgres:16-alpine -ec 'cd /data/.local/attachments && test "$(stat -c %u:%g:%a .)" = 65532:65532:700 && test -w .'
restore_compose up -d --no-build --wait db
restore_compose exec -T db pg_restore -U travelpaper -d travelpaper --single-transaction \
  --exit-on-error --no-owner --no-acl < "$BACKUP/db.dump"
restore_compose exec -T db psql -U travelpaper -d travelpaper -v ON_ERROR_STOP=1 \
  -c 'SELECT (SELECT count(*) FROM tp_books) AS books, (SELECT count(*) FROM tp_attachments) AS attachments, (SELECT count(*) FROM album_photos) AS photos'
restore_compose up -d --no-build --wait app
restore_compose exec -T app /travelpaper healthcheck
```

**演练。** 定期从最近一份备份执行上述恢复命令。抽查示例之旅的账目和小票，下载同一张照片的原件和两档预览，比对备份前记录的摘要、行数和权限。记录可恢复的时间点和恢复耗时。用 `restore_compose ps` 确认项目后用 `restore_compose down` 停掉演练实例，按保留策略清理演练卷。正式恢复时先停旧实例、阻断流量，恢复原配置和密钥，验证后再切换。全程只允许一套服务写入同一份数据。

### 上线前核对上传和下载链路

- 通过 Cloudflare 的单次请求受套餐及站点 Network 设置限制。按 [Cloudflare 的 413 说明](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/4xx-client-error/error-413/)，Free 和 Pro 标称上限为 100 MB，站点可设得更低。先核对当前站点，再检查 [cloudflared 回源配置](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/origin-parameters/) 和连接超时。
- 在 Coolify 的 Traefik 路由上检查 [入口读写超时](https://doc.traefik.io/traefik/reference/install-configuration/entrypoints/) 和 [Buffering 中间件](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/buffering/)。如有限制，`maxRequestBodyBytes` 要能容纳整件原图。避免代理缓存整包 ZIP 或记录完整查询串、请求体、Cookie 和认证头。预览仅允许浏览器私有缓存，原件和 ZIP 不缓存。
- 检查图册域名的 Cookie。预览使用 `Vary: Cookie, Authorization`，频繁轮换的 Cookie 会使整批预览失去浏览器缓存命中。检查 Cloudflare Bot Fight 等功能是否对该域名设置此类 Cookie。
- 图册的原件 PUT 只传原始字节，无 multipart 开销，应用读取超时 15 分钟。单个请求实际能通过的大小取决于链路中最小的限制、网速和超时。调大应用上限前先逐层放行。第一版没有分片续传。
- 验收使用隔离的示例之旅和生成的测试文件。分别从回环地址与对外域名登记、上传、完成、下载 99,999,999 和 100,000,000 字节，逐个比对摘要。默认配置下登记 100,000,001 字节应由应用返回 413 和实际大小、上限。判断代理边界需在测试环境先把应用上限调高，再经域名实际 PUT 边界两侧的文件，对照应用请求标识与各层状态码。测试后清理数据并还原配置。

### 预览资源和传输并发

- 生产镜像用 `CGO_ENABLED=0 go build -tags noasm -trimpath -o /out/travelpaper ./cmd/travelpaper`，固定纯 Go 的 HEIC 解码器版本，禁用其手写汇编。手动构建服务也请加 `-tags noasm`。
- Coolify Compose 给 app 设 [`mem_limit`](https://docs.docker.com/reference/compose-file/container-spec/#mem_limit) **2 GiB**，其中 Go 的[运行时软限制](https://go.dev/doc/gc-guide#Memory_limit)为 `GOMEMLIMIT=1536MiB`。粗估一张原图的解码工作区 192 MiB、一个 PDF 实例的线性内存 128 MiB、五份在读文件封装最多 145 MiB、三路附件上传的原始及封装数据约 147 MiB，合计约 612 MiB。其余供变换和重编码、客户端预览、MCP、数据库结果、导出清单、GC 与运行时使用。大书的正文和历史长度可变，这个估算不能保证峰值。观察常驻内存和 GC 后再调整，数据库与代理单独配置。
- 每个进程允许 4 路普通附件读取（含缩略图、公开配图与 MCP）和 1 路整书 ZIP，直到响应发送完毕。ZIP 逐件读取。名额已满时 HTTP 返回 429 `rate_limited` 和 `Retry-After: 5`。
- 附件和图册原件共用一个重型图片解码名额。客户端 JPEG 预览和 PDF 各有独立名额。`complete` 单独读取限量的拍摄信息。图册按编码、色深及中间副本估算每张原件的开销，预算 192 MiB，单边至多 16384 像素，最多 5000 万像素。JPEG 与 HEIC/HEIF 另限 3200 万像素，普通 8 位照片可处理 2400 万像素。渐进式 JPEG、隔行 PNG 和高位深 HEIC 按较高开销估算，TIFF 另限 400 万像素。后台解码 HEIC 前检查 `hvcC` 和各图像项内的 SPS。亮度位深、色度位深或色度格式与声明不一致，或无法确认时，停止原件解码，改用客户端预览。不支持的 HEIC 颜色矩阵也直接改用客户端预览，缺少时标成 `preview=none`，无需等待三次重试。超过预算的图册原件仍可下载。
- 前端对所有能在本地解码的图片都应在 `complete` 前上传 JPEG 预览，长边至多 2048 像素，长短边之比不超过 20，文件至多 8 MiB。服务端重新编码，优先采用原件生成的预览。上传人可在 `preview=none` 后补传。
- 图册传输另有每实例 8 个上传名额和 8 个图册 ZIP 名额。每账号在同一实例最多并行上传 2 份，跨实例同时只能打一个包。原件和预览 PUT 每次最长 15 分钟，ZIP 最长 6 小时，PUT 读取及 ZIP 写入连续 60 秒无进展会断开。打包用跨实例的短租约，异常退出后最长约两分钟自动释放。
- 每账号在同一本书最多保留 50 条未完成登记，合计上限取 2 GB 和单文件上限中的较大值。每账号最多持有 10 个尚未使用且未过期的勾选下载编号。限流时按 `Retry-After` 等待，再用原登记重试。

## 反馈

接口和角色见[站点反馈和版本](../docs/contract/api.md#站点反馈和版本里程碑-12)，部署变量与构建参数见[运维说明](../ops/README.md#反馈与站点版本)。启动后及每小时随 `cleanup` 处理超时和过期。表只存站点级数据。单站低频写入用事务级锁串行检查限额、关联和版本，验图在锁外完成。读取不等写锁，按游标分页。图片会占数据库空间，2 GiB 总量只统计处理后图片本身。

修改 `docs/contract/feedback-modules.json` 或 `feedback-phrases.json` 的代码、页面、目标状态后，在 `backend/` 运行 `go generate ./internal/feedback`，一并提交生成的查找表。只改接入状态、中文或客户端路径无需重建。
