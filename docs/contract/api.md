# 接口约定与清单

> **状态** v0.7（2026-12-22）。B11 补充提醒、确认、转账、收款、退税、存储和导出规则。B9 补充原生 App 会话与邀请通用链接。本文提供约定和接口清单。请求和返回的结构、状态码、规则名以 [`openapi.yaml`](openapi.yaml)（0.14.0）为准。
> v0.3 按 `openapi.yaml` 改正了 v0.2 里和后端不一致的地方：分页的默认值、两人同意的规则和返回、路段的 `leg_id`、附件与配图的上传字段、快照、对比与恢复的结构、等确认改动的确认结果、CSV 的列。
> v0.4 跟上 0.7.0：登录失败回首页带 `login_error`；提醒可按书筛选、待整理每本书一条带 `count`；未认领的名字直接移除；最后一个已认领的人退出时删书并可由这个人恢复；名字规则；转账的代标、代确认、代撤和离书付款人自撤；汇率并发首设返回 409；到账退税不超过含税价；CSV 新格式；快照可同时定稿；对比返回 `change_sets`；本人配图可省略原址；只读的 AI 连接不能开书。
> 字段说明见 [data-model.md](data-model.md)。

## 约定

| 事项 | 约定 |
|---|---|
| 基础路径 | `/api/v1`。例外：`/auth/*`、`/oauth/*`、`/mcp`、`/.well-known/*` 在根路径 |
| 格式 | JSON，`snake_case`。上传用 `multipart/form-data`，其中的结构化部分（`target`、`photo`）各是一个 `application/json` 部分 |
| 网页鉴权 | `tp_session` cookie。带会话的写请求必须带 `X-TP-CSRF`，取自 `GET /me` 的 `csrf_token`。开发登录免交 |
| App 鉴权 | `Authorization: Bearer <App 令牌>`，不带会话 cookie 或 CSRF。除 `/owner/` 下的站点所有者接口外，下文的网页本人接口均接受 App 会话，包含图册、文件下载和本人专属操作。批准 AI 授权仍只在浏览器完成。不能用于 `/mcp` |
| AI 和脚本鉴权 | `Authorization: Bearer <令牌>`，令牌绑定在一个 AI 连接上 |
| 列表 | `{"items": [...], "next_cursor": "..."}`。没有下一页时 `next_cursor` 为 `null`。`limit` 默认 20，范围 1–100；继续取时把上一页的 `next_cursor` 作为 `cursor` 传回。`limit` 不对返回 400；游标不认识时多数接口返回 400，回收站和改动组列表返回 404。例外：`GET /books/{book_id}/pages` 一次返回全部 |
| 局部修改 | `PATCH` 用 JSON Merge Patch：不写的字段不变，写 `null` 表示清空 |
| 并发 | 除直接收款及下文明确豁免的操作外，修改已有实体的请求都必须带 `If-Match: "<version>"`：`PATCH`、`DELETE`，以及动作型的 `POST`（认领、放弃认领、标为已订、移动、归档、两人同意的发起和同意等）。版本不对返回 409 `version_conflict`，`details.current` 是最新内容 |
| 改动组 | 每个旅书内容写入的返回带 `X-Change-Set` 头，值是所在改动组的标识。请求里带同名的头，可以把多次写入归到一组 |
| 幂等 | 直接收款和反馈提交（另有 90 天规则）必须带 `Idempotency-Key`，其他支持幂等的 `POST` 可选，24 小时内重复提交返回第一次的结果；同一个键用于不同的请求返回 422，`details.rule` 为 `idempotency_key_reused` |
| 时间 | 见 [技术方案 §4.8](../architecture.md) |

## 错误

```json
{ "error": { "code": "version_conflict", "message": "version conflict", "details": {} } }
```

- `message` 是英文小写短语，只给开发者看。前端按 `code` 显示中文；`rule_violation` 再按 `details.rule` 显示具体的一句。
- 内部错误的细节只进日志，不返回。

| 状态 | `code` | 什么时候 |
|---|---|---|
| 400 | `invalid_request` | 校验没过。`details.fields` 列出有问题的字段或请求头（例如 `If-Match`） |
| 401 | `unauthenticated` | 没登录，或令牌失效 |
| 403 | `forbidden` | AI 连接只读却尝试写入、可写但没有开书权限却开书，或这件事只能由特定的人做（例如撤销别人发起的申请） |
| 403 | `human_only` | 仅限本人通过网页或 App 操作 |
| 404 | `not_found` | 不存在，或者无权知道它存在，包括不在书里或 AI 连接未选中这本书 |
| 405 | `method_not_allowed` | 这个路径不支持这个方法。带 `Allow` 头 |
| 409 | `version_conflict` | 版本不对。`details.current` 是最新内容，其中的 `updated_by_member_id` 说明是谁刚改过 |
| 409 | `needs_second_approval` | 需要另一位同行人同意，或者没有足够的人能同意 |
| 409 | `book_archived` | 书已归档，只读 |
| 413 | `payload_too_large` | 请求体超过上限 |
| 422 | `transfer_already_sent` | 标记已转时同方向已有同金额的 `sent`，或记录收款时同方向只有其他金额的 `sent`。`details.current` 是对应的 `StoredTransfer` |
| 422 | `rule_violation` | 违反业务规则。`details.rule` 是规则名，取值是 `openapi.yaml` 里 `RuleName` 的封闭列表，前端按它做中文对照 |
| 429 | `rate_limited` | 公开分享按来源限流，有效和无效的链接分开计数。OAuth 的授权和注册限流时按 OAuth 的格式返回 `temporarily_unavailable` |
| 500 | `internal` | |
| 503 | `unavailable` | 服务暂时不可用，例如数据库连不上 |

AI 的写入被转为等确认时，返回 202，正文是 `HeldResult`：`change_set_id` 和 `status: "held"`。网页和 App 会话不会收到 202。

## 接口清单

每节标的里程碑是这些接口交付的里程碑，和 `openapi.yaml` 的 `x-milestone` 一致。

### 登录与我（里程碑 1）

本表说明网页登录。原生 App 的登录和注销见下一节。`/auth` 开头的接口在根路径，其余在 `/api/v1` 下。

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/auth/login` | 跳去 Nanako 登录。`return_to` 指定登录后回到哪，只接受站内路径 |
| GET | `/auth/callback` | 登录回调。成功时建立会话跳回站内路径；用户在 Nanako 取消（`access_denied`）时回到 `/`；其他授权错误回到 `/?login_error=server_error`、`/?login_error=temporarily_unavailable` 或 `/?login_error=authorization_failed`（其余错误），不签发会话，不带上游的错误详情，前端按这三个代码显示中文（不认识的代码显示一句通用的）后把参数从地址里去掉。回调参数无效、`state` 校验失败或身份验证失败仍返回 401。Nanako 没给显示名时保留已有名字，新账号叫"同行人" |
| POST | `/auth/logout` | 注销会话，返回 204 并清掉 cookie。之后 `GET /me` 返回 401 |
| POST | `/auth/dev-login` | 仅开发模式。传名字，直接登录，返回 204 |
| GET | `/me` | 账号资料、`csrf_token` |
| GET | `/me/attention` | 和我有关的提醒，跨我还在的所有书，分页。近的日期在前，没有日期的在后。可以用 `book_id` 只看一本书（在排序和分页之前筛选；只能传一次，空、重复或格式不对返回 400；书不存在、已删除或我看不到返回 404）。未归档的书里，我的待整理每本书合成一条 `inbox_pending`，`count` 是件数，`target` 指向最新的一件；没有待整理时没有这一条 |

归档的书停止全部提醒。行程类提醒以旅书时区为准，从截止前 3 天起显示，含今天及第三天，旅行结束次日全部停止。待订的 `booking_due` 逾期继续显示，`overdue` 为 `true`，订好、放弃或改期后重算。`decision_due` 在选定或日程日结束后消失。开售时刻先转旅书日期，开售与免费取消只显示今天到第三天。

预订、开售、免费取消只给已认领且仍在书里的负责人，待确认转账只给同样条件的收款人。未指派、未认领、已退出或被移除时，全体已认领的在书同行人都收到，`assignee_member_id` 保留原负责人或收款人，未指派为 `null`。已退出或被移除的负责人仍保留在预订中。接手时先带版本号 `PATCH` 预订，把 `assignee_member_id` 改为自己的同行人编号，再用新版本标为已订。收款人本人确认后，付款人收到为期 7 天的 `transfer_received`，撤销后消失。

### 原生 App 会话与通用链接（里程碑 9）

`/auth` 和 `/.well-known` 在根路径。从 OpenAPI 0.11.0 起，`AppSession` 与 AI 的 `Bearer` 分别校验。有 `Authorization` 时不会改用 cookie。App 的行动者为本人（`via=web`），旅书写入的幂等键跨会话有效。令牌为 `tpapp.` 加 32 个随机字节的无填充 base64url 编码，仅签发时返回，服务端只存摘要。使用后顺延 30 天，不替换令牌。失效返回 401 `unauthenticated`。邀请封面允许匿名访问，显式提交失效令牌时同样返回 401。

1. 在系统浏览器打开 `GET /auth/login`，同时传 `client=ios`、`code_challenge`、`code_challenge_method=S256`、`redirect_uri`、`state`。回调必须与配置的 `<BundleID>:/login/callback` 逐字一致。缺参数、混用 `return_to` 或未启用时返回 400，不跳转。发起登录两端共用来源限额，每来源每秒补充 1 次、容量 60，未完成状态全库最多 1024 个，10 分钟失效。
2. Nanako 回调由服务端校验，跳回登记地址时带 App 原始 `state` 和一次性 `code` 或 `login_error`。拒绝授权为 `access_denied`，其余失败同网页的三个分类。不创建网页会话。App 必须核对回调地址和 `state`。
3. 用下面的接口换取令牌。开发模式的回环实例配置了 `APP_REDIRECT_URIS` 后，也可向 `POST /auth/dev-login` 同传 `name`、`client: "ios"`、`device_name`，返回 200 和相同的 `token`。开发登录只接受 JSON 正文，带查询参数时返回 400。仅传名字仍为网页登录。App 的 `GET /me` 返回固定的 `csrf_token: "app"`，只为兼容解码。用 App 令牌调用 `POST /auth/logout` 注销当前会话，返回 204，免 CSRF。

| 方法 | 路径 | 作用 |
|---|---|---|
| POST | `/auth/app-sessions` | JSON 传 `client`、`code`、`code_verifier`、`device_name`。设备名 1–64 个码点，不能全空格或含控制、格式、行段分隔符。成功 200 返回 `{"token":"…"}`。授权码两分钟有效，绑定客户端、回调和 S256。凭据校验失败统一 401。携正确校验值重放会撤销所签发会话，结果丢失须重新登录。换取按来源另计与发起相同的限额 |
| GET | `/me/app-sessions` | 本人的有效 App 会话，新的在前，分页。返回撤销用编号、客户端、设备名、创建时间、最近使用时间、过期时间及是否当前会话。网页访问时 `current` 全为假 |
| DELETE | `/me/app-sessions/{session_id}` | 撤销本人的一个会话，立即生效。返回 204。不带版本，不经过改动组。别人的、已过期或不存在的会话均为 404 |
| GET | `/.well-known/apple-app-site-association` | 无需登录。仅声明 `/join/*` 的应用关联，公开缓存一小时。未配置时 404 |

### 旅书（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books` | 我的旅书，分页。删除后 7 天内的书也在里面，带 `deleted_at`，可以从这里恢复。自己已经退出或被移除的书不在里面；例外是我作为最后一个已认领的人退出、因此被删除的书，7 天内我仍能在这里看到并恢复 |
| POST | `/books` | 开一本。可以用 `member_names`（字符串数组，名字规则同 `NameInput`，去掉首尾空格后不能重复）同时带上同行人的名字。返回 201 和这本书 |
| GET | `/books/{book_id}` | 这本书的概览：书、**有效的**同行人、每天的摘要、几个计数、定稿信息。已经退出或被移除的同行人只在 `GET /books/{book_id}/members` 里 |
| PATCH | `/books/{book_id}` | 改书名、日期等。日期改到放不下已有内容时返回 422 `date_outside_book` |
| POST | `/books/{book_id}/archive`、`/unarchive` | |
| POST | `/books/{book_id}/deletion` | 发起删除，带 `If-Match`。书上出现 `pending_deletion`，其他同行人收到一条提醒。已认领的有效账号只有一个时直接删除（还没登录的名字没法同意，不算）。已经有一个申请时返回 422 `pending_request_exists`。返回这本书；直接删除时返回删除前的最后版本，**不带** `deleted_at`，前端按"返回里没有 `pending_deletion`"判断已经删了 |
| POST | `/books/{book_id}/deletion/approve` | 发起人以外的有效同行人同意，带 `If-Match`。发起人自己调用返回 409 `needs_second_approval`；没有待同意的申请返回 422 `no_pending_request`。成功时书已删除，返回最后版本 |
| DELETE | `/books/{book_id}/deletion` | 还没生效时是撤销申请，带 `If-Match`，**只有发起人**能撤销，别人返回 403 `forbidden`；已经删除的 7 天内是恢复，不带 `If-Match`。因最后一个已认领的人退出而删除的书，只有这个人能恢复，同时回到书里 |

### 同行人与邀请（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/members` | 按加入顺序的全部同行人，包括还没登录的名字和已经退出、被移除的记录。分页 |
| POST | `/books/{book_id}/members` | 加一个名字。有效同行人（含还没登录的名字）最多 12 人（`member_limit`），名字不能重复（`member_name_taken`）。名字规则见 `NameInput`：去掉首尾空格后 1–20 个码点；可以有表情（含变体选择符 U+FE0F、零宽连接符 U+200D）；不能有换行、制表、控制字符、零宽空格 U+200B、行或段落分隔符和双向控制符，放在首尾也不行，否则 400 |
| PATCH | `/books/{book_id}/members/{member_id}` | 改名字，规则同上。已认领的名字只能本人改 |
| POST | `/books/{book_id}/members/{member_id}/unclaim` | 解除认领，只能对自己 |
| POST | `/books/{book_id}/members/me/leave` | 退出，带 `If-Match`（自己的版本）。有没结清的余额也不阻止，提醒由前端做。返回自己（`status: "left"`）。之后这本书对自己返回 404，只有一个例外：自己标的、还没被确认的"已转"仍可撤销（见账本）。自己是最后一个已认领的人时（还有未认领的名字也一样），同一个改动组里删除这本书，7 天内自己可以从"我的旅书"恢复 |
| POST | `/books/{book_id}/members/{member_id}/removal` | 带 `If-Match`（这位同行人的版本）。**未认领的名字**：任何在书的同行人直接移除，不需要别人同意、不限人数，返回这个名字（`status: "removed"`、`pending_removal: null`）；改动组可以撤回，历史安排和账都留着。**已认领的人**：发起移除，这位同行人身上出现 `pending_removal`；已经有一个申请返回 422 `pending_request_exists`；只数已认领的有效账号，被移除的人不算，剩下的不到 2 个时返回 409 `needs_second_approval`。对自己发起返回 403 `forbidden`。返回这位同行人 |
| POST | `/books/{book_id}/members/{member_id}/removal/approve` | 发起人和被移除的人以外的有效同行人同意，带 `If-Match`。发起人或被移除的人调用返回 409 `needs_second_approval`；没有待同意的申请返回 422 `no_pending_request`。返回这位同行人（`status: "removed"`）。移除已认领的人时，同一组里关掉还开着的邀请链接 |
| DELETE | `/books/{book_id}/members/{member_id}/removal` | 撤销移除的申请，带 `If-Match`。**只有发起人**能撤销，别人返回 403 `forbidden`。成功返回 204，没有正文 |
| GET | `/books/{book_id}/invite` | 邀请链接的状态和地址 |
| PUT | `/books/{book_id}/invite` | 打开、关闭、换一个新链接。请求体：`enabled`，以及 `rotate: true` 表示换一个新链接。不带 `If-Match`，也不改变书的版本。返回 `InviteState` |
| GET | `/invites/{token}` | 不用登录。封面信息：标题、日期、谁邀请的、有哪些待认领的名字 |
| POST | `/invites/{token}/accept` | 认领一个名字（带 `member_id`），或者用账号的名字加入（不带）。不带 `If-Match`。已经是同行人时直接返回。要认领的名字刚被别人认领了，返回 422 `member_already_claimed` |

### 行程（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/days` | 每天的摘要 |
| GET | `/books/{book_id}/days/{date}` | 这一天的全部：日程项、路段、检查提示 |
| PATCH | `/books/{book_id}/days/{date}` | 城市、标题，带 `If-Match`（这一天的 `version`，从没改过为 `"0"`）。在改动组里是一条 `entity` 为 `day`、`entity_id` 为 `null`、带 `date` 的操作。配图用 `POST /books/{book_id}/photos` 加 |
| POST | `/books/{book_id}/items` | 新建，按时刻放进当天，没有时刻的放最后。每天最多 300 条（`day_item_limit`） |
| GET PATCH DELETE | `/books/{book_id}/items/{item_id}` | 改类型时，原来的 `transport` 或 `stay` 详情和新类型对不上的，要在同一个补丁里显式写 `null` 清掉，否则返回 422 `item_type_details_mismatch` |
| POST | `/books/{book_id}/items/{item_id}/move` | 挪到某一天、某一条之后 |
| PUT | `/books/{book_id}/legs` | 按日期和两端的日程项写一个路段，有就改，没有就加。`mode` 必填。路段已经存在时要带 `If-Match`，并建议带 `leg_id`（看到的那个路段的标识）：`leg_id` 和现在的路段不符，或者不带 `leg_id` 而版本能对上这两端的多个历史路段时，返回 409 `version_conflict`；路段不存在却带了 `leg_id` 或 `If-Match` 返回 404 |
| PATCH DELETE | `/books/{book_id}/legs/{leg_id}` | |
| GET POST | `/books/{book_id}/bookings` | 列表分页，按最晚预订日期排，没有日期的在后 |
| PATCH DELETE | `/books/{book_id}/bookings/{booking_id}` | |
| POST | `/books/{book_id}/bookings/{booking_id}/claim`、`/unclaim`、`/mark-booked` | `claim` 时已经有别人认领返回 422 `booking_already_claimed`。`mark-booked` 的请求体：`paid`（`Money`）、`confirmation_no`，都可以不带；里程碑 2 起可以带 `record_expense: true`，同时记一笔账 |

### 动态与回收站（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/changes` | 改动组列表，新的在前，分页。可以用 `status` 过滤，例如 `status=held` 只看等确认的。列表里每一组都带 `ops`，最多前 20 条；`op_count` 是总数，超出的用详情接口取 |
| GET | `/books/{book_id}/changes/{change_set_id}` | 一组改动的每一条 |
| POST | `/books/{book_id}/changes/{change_set_id}/revert` | 整组撤回，或者用 `op_ids` 只撤其中几条。返回 `RevertResult`：逐条的结果，被跳过的写明原因 |
| POST | `/books/{book_id}/changes/{change_set_id}/confirm`、`/discard` | 让等确认的一组生效，或者丢弃。仅限这组改动的本人在网页或 App 操作。别的同行人调用返回 403 `forbidden`，AI 调用返回 403 `human_only`。两者都返回这一组（`ChangeSet`）和新状态。`confirm` 按序合并同组连续编辑，仍跳过组外改动。移动以确认时目标日的顺序和原锚点为准。跳过的操作在 `skipped` 里，原因包括 `changed_since`、`settled` 和锚点已不在目标日的 `anchor_missing`；全部跳过时这一组变成 `discarded` |
| GET | `/books/{book_id}/trash` | 最近 30 天删掉的东西，`TrashEntry` 的列表，分页。别人的个人花费和别人看不到的附件不在里面 |
| POST | `/books/{book_id}/trash/{trash_id}/restore` | 恢复回收站里的一条。`trash_id` 是这一次删除的标识，不是那条内容的标识，所以旧页面不会误恢复后来的另一次删除。我看不到的那几种返回 404。返回恢复后的那条内容 |

### 账本（里程碑 2）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET POST | `/books/{book_id}/expenses` | 列表新的在前，分页（默认 20，最多 100）。可以用 `date`、`category`、`member_id`（付了钱或者分摊到的人）、`item_id`、`tax_refund`（`any` 或某个状态）筛选。别人的个人花费不出现在列表里。新建时只有 `amount` 必填，其余的默认值：`date` 是目的地的今天，`payers` 是我，`split` 是所有人均分，`category` 是 `other` |
| GET PATCH DELETE | `/books/{book_id}/expenses/{expense_id}` | 写入合并后 `tax_refund.tax_included` 不得大于原币 `amount`，超出时返回 422 `rule_violation` 和 `details.rule=tax_included_exceeds_amount`。旧账仍可读，编辑时须同时更正或清除退税。编辑时 `split` 没改就不用带；原来分摊里已经退出的人仍然合法 |
| GET | `/books/{book_id}/balances` | `BalanceSummary`：每个人的余额、我的应收应付、下一笔建议谁付。换算不了的账不计入。`settled` 见下 |
| GET | `/books/{book_id}/settlement` | `Settlement`：建议的转账，加已经标记的转账。`settled` 为 `true` 要同时满足：有共同的账、每笔共同账的 `effective` 都不为 `null`、没有因为缺汇率而没计入的到账退税、每个人的净额为零、没有在途的转账。个人花费不影响 |
| POST | `/books/{book_id}/transfers` | 标为已转。已有同付款人、收款人和金额的 `sent` 时返回 422 `transfer_already_sent` 和 `details.current`，确认或撤销后可再标。请求体：`from_member_id`、`to_member_id`、`amount`（结算货币）。付款人本人标；付款人还没登录、已经退出或被移除时，在书的同行人都可以代标。收款人还没登录、已经退出或被移除时，只能由本人在网页或 App 标记，标了直接成为 `confirmed`（一步结清），AI 返回 403 `human_only`；其余先为 `sent` |
| POST | `/books/{book_id}/transfers/{transfer_id}/confirm` | 确认收到，带 `If-Match`，仅限本人在网页或 App 操作（AI 返回 403 `human_only`）。收款人本人确认；收款人已经退出、被移除或不再被认领时，在书的同行人都可以代为确认。别的人返回 403 `forbidden`。已经确认过返回 422 `not_sent` |
| DELETE | `/books/{book_id}/transfers/{transfer_id}` | 撤销"已转"，带 `If-Match`，仅限本人在网页或 App 操作，成功返回 204，经改动组。还没确认的：付款人本人或标记的人能撤；付款人已经退出或被移除时，在书的同行人都能撤。一步结清的（标记时直接 `confirmed`）：只有标记的人能撤。分两步确认的不能撤，纠错另记一笔反向转账。无权的在书同行人返回 403 `forbidden`；已经确认的返回 422 `already_confirmed`。**主动退出的付款人**仍可撤销自己标的、还在途的那笔（按编号和当前版本；或者不传 `op_ids` 撤回只含这条标记的原改动组），不能借此读书或做别的；不满足条件时（版本过时、已确认、已撤销后重试、被移除、书已归档或删除）一律 404。已知现象：撤销成功后用同一个 `Idempotency-Key` 重试整组撤回也返回 404，前端当作"已经处理过了" |
| GET | `/books/{book_id}/rates` | `RateTable`。`missing` 也列出到账或在途退税用到、还没约定汇率的币种 |
| PUT | `/books/{book_id}/rates/{currency}` | 约定或修改一种货币的汇率。请求体：`rate`。新建时不带 `If-Match`，已经有的要带；已经有却没带（例如两个人同时第一次约定，后到的那个）或者版本过时，都返回 409 `version_conflict`，`details.current` 是现在的汇率；`If-Match` 格式不对返回 400。改了之后全书重算，实际扣款仍优先 |
| GET | `/books/{book_id}/budget` | `Budget`：预算和实际，按天、按类别、按人 |
| GET | `/books/{book_id}/tax-refunds` | `TaxRefundOverview`：退税清单，按护照分组，三个合计。推进一笔的状态用 `PATCH` 那笔账的 `tax_refund`；标为已到账时 `refunded` 不能超过 `tax_included`，超出时返回 422 `rule_violation`（`details.rule=tax_refund_exceeds_included`），新建和合并修改都一样 |
| GET | `/books/{book_id}/expenses.csv` | 导出明细，靠网页或 App 会话。`text/csv`，UTF-8 带 BOM，`Content-Disposition: attachment; filename="expenses.csv"`。共同的账和我自己的个人花费。列：`id`、`date`、`description`、`category`、`amount`、`currency`、`charged_amount`、`charged_currency`、`effective_amount`、`settle_currency`、`split_mode`、`tax_refund_status`、`payers`、`participants`；金额按各自币种的小数位输出（例如 `660.00`、`13200`），没填的扣款和换算不了的实际花费为空；`payers`、`participants` 是付款人和分摊人在书里的名字，按保存的顺序用顿号连接；可能被表格当成公式的说明和名字前面加一个单引号 |

`/balances` 与 `/tax-refunds` 同时返回结算币的 `refund_summary`。`shared` 是全部共同购买，`mine` 是我付款的共同份额加我的个人购买，两者不能相加。每个口径分别返回在途预计金额 `in_transit`、未达门槛预计金额 `below_threshold`、以上两类缺汇率而未计入的消费笔数 `missing_rate_count`，以及无适用门槛的待确认笔数 `unknown_threshold_count`。旧 `pending_refunds` 改为排除未达门槛的购买。原清单 `totals` 仍按当地币和登记状态统计，含未达门槛的购买，显示在途金额请读新字段。

### 收款人记录收款（里程碑 11）

| 方法 | 路径 | 作用 |
|---|---|---|
| POST | `/books/{book_id}/transfers/received` | 网页或 App 的收款人本人记录收款。无论新建还是确认已有记录，都要传 `Idempotency-Key`，不能传 `If-Match`。缺少幂等键或传入版本都返回 400，AI 返回 403 `human_only`。请求与标记已转相同，`to_member_id` 必须是本人。已有同方向 `sent` 时，确认同金额且标识最小的原记录并返回 200，不再新建。仅有不同金额在途时返回 422 `transfer_already_sent` 和同方向标识最小的 `details.current`。没有在途时直接存为 `confirmed` 并返回 201，不能超过付款人净欠和收款人净应收的较小值，超出返回 422 `rule_violation`，`details.rule=receipt_exceeds_balance`。只有记录账号能撤销这笔一步确认。成功均返回 `StoredTransfer` |

### AI 连接与历史（里程碑 3）

“只能本人”指由本人在网页或 App 操作。AI 调用返回 403 `human_only`。

退出、被移除或解除认领后，原有 AI 连接不再包含这本书。重新加入、撤回移除后重新认领、最后一人退出后恢复旅书，都要本人重新勾选。移除申请还没生效、单纯删书再恢复，都不改变范围。

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/me/ai-connections` | 我自己的 `AIConnection` 列表，分页。只能本人 |
| PATCH | `/me/ai-connections/{connection_id}` | 改范围和开关，带 `If-Match`。请求体是下面任意几项：`book_ids`（只能是我在的书，否则 400）、`access`、`can_create_books`、`hold_changes`。只有能写的连接能开书：合并后 `access` 为 `read` 而 `can_create_books` 为 `true` 时返回 400（字段 `can_create_books`），降为只读要同时传 `"can_create_books": false`。返回改好的 `AIConnection`。只能本人 |
| DELETE | `/me/ai-connections/{connection_id}` | 断开，带 `If-Match`。立刻生效，发出的令牌马上失效，不能撤回。返回 204。之前的改动组不受影响。只能本人 |
| GET | `/books/{book_id}/snapshots` | 各版，新的在前，`SnapshotList`，分页 |
| POST | `/books/{book_id}/snapshots` | 存一版。请求体：`name`（必填）、`final`（布尔，默认 `false`）。返回 201 和这一版（`kind` 为 `manual`），带 `X-Change-Set`。`final: true` 仅限本人通过网页或 App 提交（AI 返回 403 `human_only`）：直接存为当前定稿（`kind` 为 `final`），一个改动组完成，不另存手动版；撤回这个改动组恢复上一版定稿 |
| POST | `/books/{book_id}/snapshots/{snapshot_id}/set-final` | 设为定稿：复制所选的那一版，新建一版 `kind` 为 `final` 的当前定稿，原来那版和旧定稿都保留。请求体可带 `name`；不带时沿用原名，原来那版没有名字（自动存的）时必须带，否则 400。返回 201 和新的定稿。只能本人 |
| GET | `/books/{book_id}/compare` | `Compare`。参数：`from`（快照标识）、`to`（快照标识或 `now`）、`via_ai_only`。返回 `from`、`to`、`summary`、`sections`、`change_sets`；每节是 `key`（日期，或 `bookings` `ledger` `pages`）、`label`、`entries`（`CompareEntry` 的数组）。`change_sets` 是返回的条目引用到、我看得到的改动组（`CompareChangeSet`），按条目第一次引用的顺序去重，没有时为 `[]` |
| POST | `/books/{book_id}/snapshots/{snapshot_id}/restore` | 整版恢复。请求体：`scopes`（`itinerary` `bookings` `ledger` `pages`，不写时是除账本外的三项）。先自动存一版 `auto_restore`，再改回去，作为一个改动组，已结清的账跳过。返回 `RestoreResult`。只能本人 |
| POST | `/books/{book_id}/compare/restore` | 三种请求体选一种：恢复一处 `{from, entity, entity_id, field?}`；恢复某一天自己的字段 `{from, entity: "day", date, field?}`；按改动组恢复 `{change_set_id}`。前两种必须带 `If-Match`（这条内容现在的版本，即 `CompareEntry.version`，现在不存在时为 `"0"`），过时返回 409；按改动组恢复时逐条核对版本，跳过之后被改过的。已结清的账始终跳过。返回 `RestoreResult` |

恢复和撤回一样是新的改动组：要反悔，就撤回它（`POST …/changes/{change_set_id}/revert`）。整版恢复之前自动存的那一版，从快照列表里找最新的 `auto_restore`。

MCP 服务在 `/mcp`，授权相关的端点在 `/oauth` 和 `/.well-known` 下，按 MCP 规范来。工具见 [mcp-tools.md](mcp-tools.md)。

### 附件、待整理、配图（里程碑 4）

附件只收图片和 PDF，单个不超过 20 MiB；服务端处理后存为 JPEG、PNG 或 PDF。文件不合要求返回 400 `invalid_request`；太大或超过按格式估算的解码预算返回 413 `payload_too_large`。别人看不到的附件（别人的待整理、别人个人花费的小票），对我一律是 404，在动态和回收站里也不出现。

附件、独立配图与图册原件共用账号和全站配额，超额时返回 422 `rule_violation` 和 `details.rule=storage_quota_exceeded`。本地存储可用空间不足时，新上传返回 503 `unavailable` 和 `Retry-After: 30`。附件原件、缩略图、公开配图和旅书 ZIP 的并发名额占满时返回 429 `rate_limited` 和 `Retry-After: 5`。

挂在某条内容上的附件**没有列表接口**：账、预订、日程项各自带 `attachment_ids`（没有时省略），逐个用 `GET /books/{book_id}/attachments/{attachment_id}` 取。

| 方法 | 路径 | 作用 |
|---|---|---|
| POST | `/books/{book_id}/attachments` | 上传，`multipart/form-data`，字段见 `UploadAttachmentInput`：`file`（必填，只一个）、`target`（可选，一个 `application/json` 部分：`{"type": "expense" \| "booking" \| "item", "id": "…"}`）、`taken_at`（可选）。不带 `target` 进我的待整理。每个目标最多 100 份凭证（`attachment_limit`）。返回 201 和 `Attachment`，带 `X-Change-Set`；请求带 `X-Change-Set` 可以把一次选的几张归到同一组 |
| GET | `/books/{book_id}/inbox` | 我的待整理，`InboxList`，新的在前，分页。只有自己的 |
| GET DELETE | `/books/{book_id}/attachments/{attachment_id}` | `DELETE` 带 `If-Match`，进回收站，返回 204 和 `X-Change-Set` |
| GET | `/books/{book_id}/attachments/{attachment_id}/content`、`/thumb` | 文件本身和缩略图，过权限检查，靠网页或 App 会话。网页不把这两个地址直接放进 `<img src>` 给别人，也没有可以猜到的公开地址 |
| POST | `/books/{book_id}/attachments/{attachment_id}/file` | 把我的待整理归到某笔账、某个预订或某条日程。带 `If-Match`（附件的版本）。请求体 `FileAttachmentInput`：`{"target": {"type": …, "id": …}}`。归到账上 `role` 变成 `receipt`，其余变成 `voucher`。已经归档过返回 422 `attachment_already_filed` |
| POST | `/books/{book_id}/photos` | 用 `multipart/form-data` 上传配图（`AddPhotoInput`）。必填 `file`（只能是图片）、`target`（JSON，`PhotoTarget` 的 `{type, id}`，`day` 的 `id` 是日期）和 `photo`（JSON，`PhotoSourceInput`），可选 `taken_at`。`photo.origin` 必填。`external` 和 `ai_generated` 还须提供真实来源名 `source_name` 和 HTTPS 原址 `source_url`。`own` 的这两项都可省略或传 `null`，缺少来源名时取上传者当时在书里的名字。**不带** `If-Match`。每个目标最多 6 张（`photo_limit`），默认显示最早的一张。AI 生成的图不能放到住宿或景点的日程项上（`photo_origin_restricted`）。返回 201 和 `Attachment` |
| GET | `/rules/{country}` | 规则资料：退税门槛、订票开售时间、核实日期、来源。不用登录 |

### 旅书阅读、页面、分享、导出（里程碑 5）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/pages` | 所有自由页面，`{"items": [Page], "next_cursor": null}`，一次返回全部，按 `sort` 排好。包括 `kind` 为 `original` 的原文页 |
| POST | `/books/{book_id}/pages` | 请求体：`title`（必填）、`body_md`、`pinned_date`（可空，要在旅行日期内）。新页面放在最后，`kind` 为 `page`。返回 201 和 `Page` |
| GET PATCH DELETE | `/books/{book_id}/pages/{page_id}` | `PATCH` 可改 `title`、`body_md`、`pinned_date`，带 `If-Match`。`DELETE` 带 `If-Match`，返回 204，页面进回收站 |
| POST | `/books/{book_id}/pages/{page_id}/move` | 调整页面顺序：请求体 `after_page_id`（`null` 表示放到最前），带 `If-Match`。返回 `Page` |
| GET | `/books/{book_id}/journal/{date}` | `DayJournal`：这一天所有人的手记。日期不在旅行范围内返回 404 |
| PUT | `/books/{book_id}/journal/{date}` | 写**本人**的这一天，请求体只有 `body_md`。本人这天已经有手记时必须带 `If-Match`，没带或者版本不对都返回 409，`details.current` 是本人现在的那条；还没有时不带。`body_md` 为 `null` 或空字符串表示删掉。返回 `DayJournal` |
| GET | `/books/{book_id}/share` | `ShareSettings` |
| PUT | `/books/{book_id}/share` | 仅限本人在网页或 App 操作。请求体 `SharePatch`（都可以不带，不带的不变）：`enabled`、`mode`、`expires_at` 或 `expires_on`（至多一个）、`include`（按键合并）、`rotate: true`。`include.journals` 只能是 `false`：手记不公开。必须带 `If-Match`（`ShareSettings.version`，从没保存过为 `"0"`）。`mode` 设为 `final` 而书没有定稿时返回 422 `no_final`。返回 `ShareSettings`。书归档后仍然可以改 |
| GET | `/public/books/{token}` | 不用登录，不看 cookie，不要 CSRF。返回 `PublicBook`，由服务端按白名单拼出来。链接关了、换过、过期、从来不存在，一律返回同样的 404。响应禁止索引和缓存 |
| GET | `/public/books/{token}/photos/{photo_id}` | 只读链接里的配图文件，只对此刻出现在这本 `PublicBook` 里的配图有效，其余 404 |
| GET | `/books/{book_id}/export` | 文件下载。`format=markdown` 或 `format=archive`（ZIP：`attachments/` 下的文件、`book.json`、`history.json`）。只含本人能看到的内容。跳过已丢失的附件，有缺件时追加 `missing.json`，其中 `attachment_ids` 按导出顺序列出缺件标识。其他读取、校验或传输错误仍会中断导出。Markdown 里的路段写成固定的词和分钟数，例如"→ 地铁 · 20 分钟"。`format` 缺失、重复或不对返回 400 |

### 共享图册（里程碑 8）

仅限已认领名字的同行人的网页或 App 会话。非同行人统一返回 404，分享链接和 AI 连接无权读取。使用网页会话的写请求仍须带 X-TP-CSRF。只有设为配图使用改动组和可选的 Idempotency-Key。便携导出（`format=archive`）不含图册。原件和 ZIP 均为 private, no-store。两档预览均为 private, max-age=31536000, immutable，带 ETag，匹配 If-None-Match 时仍先鉴权再返回 304。两档预览的 200 和 304 都带 `Vary: Cookie, Authorization`，按会话和认证头隔离浏览器缓存。

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/album` | 查看图册概况。按天、景点、上传人统计，返回未归类张数、已用容量和两个上限。 |
| GET | `/books/{book_id}/album/activity` | 分页查看上传动态。同一上传人同一归属相邻上传间隔不超过十分钟合并，按最后上传时间倒序。前端按时间并入动态，不可撤回。 |
| GET | `/books/{book_id}/album/photos` | 分页列出照片。默认只列 ready。date、item_id、member_id、unsorted、without_item 取交集。state=uploading 只看自己未完成的登记，state=deleted 只看自己可恢复的照片。原 deleted=true 仍可用，不能与 state 同传。按日期、拍摄时间、登记时间、编号升序，空值排最后。 |
| POST | `/books/{book_id}/album/photos` | 登记原件并预留容量。同书同账号同摘要返回原记录和 200，不覆盖归属或自动恢复。新记录返回 201。未完成登记 24 小时后清理。按书加锁后检查容量计数器并预留字节。可成对传 width、height 供预览前占位，各为 1 至 16384 的整数，长短边之比不超过 20。超过时省略两项。可传 declared_mime，视频声明或常见视频扩展名返回 422 video_not_supported。 |
| PUT | `/books/{book_id}/album/photos/{id}/content` | 上传原件字节。仅上传者，其他同行人 404。以 application/octet-stream 传完整原件。核验大小和 SHA-256 后返回 204，重试不会替换已收齐的原件。内容识别为视频返回 422 video_not_supported，未知格式仅允许下列图片或 RAW 扩展名。 |
| PUT | `/books/{book_id}/album/photos/{id}/preview` | 客户端预览。仅上传者，其他同行人 404。完成前或完成后 preview 尚未 ready 时可传长边不超过 2048 像素、长短边之比不超过 20 的 JPEG，最多 8 MiB。preview=none 时补传会重新排队。服务端重编码，仅在原件无法生成预览时采用。生成中重复传输不覆盖已接收的预览。已就绪时直接返回 204，预览不再改变。 |
| POST | `/books/{book_id}/album/photos/{id}/complete` | 完成上传。仅上传者，其他同行人 404。校验通过转 ready，预览异步生成。缺少完整原件返回 422。重复完成返回当前记录，不重复记动态。 |
| GET | `/books/{book_id}/album/photos/{id}` | 读取元数据。上传中和保留期内已删除的记录仅上传者可见。 |
| GET | `/books/{book_id}/album/photos/{id}/thumb` | 读取长边至多 400 像素的预览。仅 ready 且预览就绪时可取，其他情况返回 404。JPEG 已按方向摆正且不带拍摄信息。 |
| GET | `/books/{book_id}/album/photos/{id}/preview` | 读取长边至多 2048 像素的预览。仅 ready 且预览就绪时可取，其他情况返回 404。JPEG 已按方向摆正且不带拍摄信息。 |
| GET | `/books/{book_id}/album/photos/{id}/original` | 下载原件。始终以附件返回原始字节，非 ASCII 原文件名使用 filename*=UTF-8'' 加百分号编码，ASCII 名使用 filename。支持单段 Range，忽略多段、格式错误和未知单位，返回 200。 |
| PATCH | `/books/{book_id}/album/photos/{id}` | 修改归属。所有同行人可改，If-Match 传照片版本。 |
| POST | `/books/{book_id}/album/photos/move` | 批量修改归属。最多 200 张，逐张提供版本，原子提交，按请求顺序返回。 |
| POST | `/books/{book_id}/album/photos/delete` | 批量删除本人已完成的照片。1 至 200 张，逐张提供版本，原子提交，按请求顺序返回。 |
| POST | `/books/{book_id}/album/photos/restore` | 批量恢复本人保留期内的照片。1 至 200 张，逐张提供版本，原子提交，按请求顺序返回。 |
| DELETE | `/books/{book_id}/album/photos/{id}` | 删除照片或取消登记。仅上传者，If-Match 传照片版本。ready 返回删除后的记录，保留 30 天。uploading 硬删除并立即释放容量，返回 204。 |
| POST | `/books/{book_id}/album/photos/{id}/restore` | 恢复照片。仅上传者，If-Match 传已删除版本。保留期满返回 404。 |
| POST | `/books/{book_id}/album/photos/{id}/use-as-cover` | 设为某天或日程项主图。传目标的 If-Match，未编辑的日期传 0。需要 ready 大图，未就绪返回 409 preview_not_ready。由预览生成独立配图并选为主图，同组可撤回。 |
| POST | `/books/{book_id}/album/downloads` | 登记勾选下载。提交 1 至 10000 个不同编号，任一不可见返回 404。归档后仍可用。返回 selection 和 expires_at，五分钟内由当前会话直接 GET 下载。使用 32 字节随机值的无填充 base64url 编码，每个账号跨书最多持有 10 个未过期且未使用的编号。 |
| GET | `/books/{book_id}/album/download` | 批量下载原件。传 selection 或列表归属筛选，不能混用。省略时下载整本书。编号绑定本书、账号及会话，GET 原子消费一次，过期、重用或越权返回 404，HEAD 不消费。只打包 ready 原件，ZIP64 流式存储不压缩。路径为 第N天 MM-DD/景点名/上传人/原文件名，无景点省略景点层，未归类为 未归类/上传人/原文件名。各段按 NFC 规范化，控制符、双向格式符、斜杠、反斜杠及系统保留符替换为下划线，去除首尾空格和点，空段及 .. 用下划线，保留名加下划线前缀。每段最多 225 个 UTF-8 字节，重名在扩展名前另加 (2)、(3) 等序号。修改时间按书时区取拍摄时间，缺失时用登记时间。存储中已不存在的原件跳过，在包末 missing.txt 每行列出一个缺失的照片编号。每账号同时限一包，冲突返回 409 download_in_progress。 |

#### 续传准备、浏览和整理

- 登记前先计算整份文件的 SHA-256，按小写十六进制提交。[SubtleCrypto.digest](https://developer.mozilla.org/en-US/docs/Web/API/SubtleCrypto/digest) 需要一次提供全部字节，浏览器处理 100 MB 文件时建议分块输入增量哈希实现，不能把各块的摘要拼接起来。原件仍用一个完整 PUT 发送。刷新后以 `state=uploading` 找到未完成登记，核对摘要后重传或逐张取消。
- 前端对所有能在本地解码的照片都应在 `complete` 前上传 JPEG 预览。`needs_client_preview` 按文件名、声明类型、字节数和可选尺寸估算普通 8 位图片的解码预算。格式不支持或超预算时为真，为假也不能保证解码成功。能从原件生成预览时以原件为准，宽高取摆正后的原件尺寸。采用客户端 JPEG 时以其摆正后的实测尺寸替换登记值。完成后若 `preview=none`，上传者可补传预览再轮询。补传只更新预览，原图和动态不变。
- `date` 配合 `without_item=true` 只取该日还没有景点的照片，可加上传人筛选。此时必须提供日期，不能加 `item_id` 或 `unsorted=true`。列表和 ZIP 都支持。分页时原样带回 `next_cursor` 和相同筛选。照片与动态游标记录排序值，即使上一页末项被删除、被移走或合并，仍可继续。分页期间内容可变化。
- 已退出上传人的显示名用 `uploaded_by_member_id` 在 `GET /books/{book_id}/members` 的成员列表中逐页查找。批量删除与恢复都只接收 `photos` 数组，每项给出 `id` 和 `version`，编号不重复。任一照片不可操作或版本冲突则整个批次回滚。
- 原名不允许路径、控制字符或 Unicode Cf 格式字符。按内容识别不了的文件仅接受以下扩展名，不区分大小写。`jpg jpeg jpe png gif webp tif tiff heic heif avif jxl bmp dng raw cr2 cr3 nef nrw arw orf raf rw2 pef srw crw 3fr iiq erf mrw x3f sr2 kdc`。允许的未知文件仍用 `application/octet-stream`，文件名和内容始终当作不可信输入。

#### 图册错误码补充

- 413 `payload_too_large` 表示登记的单文件超限，409 `album_full` 表示本书容量不足。前者用 `details.size` 给出本次文件大小，后者用 `details.used_bytes` 给出本书占用，`details.limit_bytes` 是相应上限。
- 422 `checksum_mismatch` 表示大小或摘要不符。可在同一编号下重传原件并重新完成。
- 422 `video_not_supported` 表示不支持视频，409 `preview_not_ready` 表示暂无可用大图，409 `download_in_progress` 表示已有 ZIP 下载。
- 416 无正文，`Content-Range` 给出原件总长度。
- 409 `version_conflict` 的 `details.current` 在整理和删除时为照片，设为配图时为目标日期或日程项。
- 400 `invalid_request` 包括批量下载的参数格式错误、混用编号与筛选、冲突的列表筛选和游标无效。
- 409 `upload_reservation_limit` 表示本人在本书尚未完成的登记达到 50 条或预留总量超限。默认上限 2 GB。若管理员提高单件上限到 2 GB 以上，至少允许登记一件。前端应边传边登记，完成或取消后再登记下一批，避免一次登记数百张照片。
- 422 `unsupported_album_file` 表示内容未识别且扩展名不在上述清单中。登记仍在，需更正文件名时先取消原登记。
- 429 传输限流附 `Retry-After` 秒数。`upload_in_progress` 表示同一照片正在传输或此账号已有两个并行 PUT，`album_busy` 表示服务器的同类名额已满，`download_limit` 表示此账号待用的勾选下载编号已满。上传和 ZIP 各有独立的名额，读写无进展 60 秒时断开。单次 PUT 最长 15 分钟，单次 ZIP 下载最长 6 小时。客户端应重用已登记的编号。

### 站点反馈和版本（里程碑 12）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/version` | 公开。`commit` 为构建时提交号的前 12 位小写十六进制，缺失为 `unknown`，网页也用这个值 |
| POST | `/me/feedback` | 本人提交，返回 201 和 `FeedbackReceipt` |
| GET | `/me/feedback` | 本人的反馈，含每条 `unread` |
| GET DELETE | `/me/feedback/{id}` | 本人查看详情和时间线、撤回 |
| POST | `/me/feedback/{id}/replies` | `answer` 回答、`still_broken` 还是不行、`reopen` 再说一句。除 `still_broken` 外必带 `text`（1–2000 码点） |
| POST | `/me/feedback/{id}/resolve` | 已解决，发 `{}` |
| POST | `/me/feedback/seen` | `{id,version}` 清除一条到所见版本为止的未读。旧版本不清新进展，未来版本 400 |
| GET | `/owner/feedback` | 全站列表。可用 HEAD 探测权限 |
| GET PATCH DELETE | `/owner/feedback/{id}` | 详情和完整事件、处理、删除 |
| GET | `/owner/feedback/{id}/screenshot` | 取 JPEG 或 PNG，仅此接口可取图，无图 404 |
| GET | `/feedback-queue` | 读取令牌。一次最多 20 条 `received`，跳过已关联或有草稿的。还是不行优先，其次出错了，其余按进入队列时间、编号升序。只带本人原文、本人历次补充和白名单字段，不带请求编号 |
| GET | `/feedback-queue/status` | 写入令牌。现存状态 `items` 和近 30 天 `withdrawn_ids` 合并按编号升序分页，页大小是两者之和 |
| PATCH | `/feedback-queue/{id}` | 写入令牌。成功和冲突都只给 `FeedbackState`，不含身份、原文、回复、截图、草稿内容 |

**鉴权和并发**　`/me/feedback` 系列收网页登录或 App 会话，AI 为 403 `human_only`，未登录或仅持分享链接为 401。`/owner/` 仅限 `FEEDBACK_OWNER_USER_IDS` 中的网页账号，其他身份（含 App）均 404。网页写请求校验 CSRF。别人的、过期、已删或不存在均 404。反馈不收 `X-Change-Set`。两种 PATCH、回复、解决必须且仅它们可带 `If-Match`，冲突 409 只返回本身份可见的 `details.current`。删除和已读成功为 204。本人及所有者列表按创建时间、编号倒序。读取无副作用，按通则分页，不持久缓存响应。

队列仅收单个 `Authorization: Bearer`，令牌为 `tpfb.` 加随机 32 字节的无填充 base64url。两枚各生成一次，服务端只存完整令牌的 SHA-256 小写十六进制摘要。未配置对应入口 404，否则不匹配、混带会话均 401。专用令牌走其他入口（含 HEAD、公开页、MCP）始终 401。只通过 HTTPS 访问队列，不在查询参数传令牌。

**提交**　严格按 `FeedbackUpload` 发送 multipart，一个 `application/json` 的 `payload` 和可选一个 `screenshot`。总长 ≤10 MiB + 64 KiB。截图只收真实 JPEG、静态 PNG、单帧 GIF、静态 WebP，方向校正后去元数据，丢弃原件和文件名。前后各 ≤10 MiB，单边 ≤16384、≤3200 万像素，沿用附件解码预算。超限 413，伪造、动画、未知字段、重复或不合法值 400。全站处理后截图限 2 GiB，满时 422 `feedback_screenshot_quota_exceeded`，可去图重提。每账号滚动 1 小时 5 条、24 小时 20 条，只计首次成功，删除不返还。429 按 `Retry-After` 秒等待。

首次实际发送前持久化 `Idempotency-Key`，格式 `fb1.<首次发送 Unix 秒>.<小写随机 UUID v4>`。按站点和账号隔离待发数据，重试用原键和原内容，刷新会话和 CSRF。首次提交与成功重放均为 201，如 `{"id":"0195f000-0000-7000-8000-000000000001","created_at":"2026-12-24T10:00:00Z"}`。比较规范化字段和截图字节，不比较 multipart 边界。不同内容 422 `idempotency_key_reused`，键龄满 90 天 422 `feedback_key_expired`，快超过 5 分钟、无键或多键 400。撤回后在窗口内重放返回 410 `{"error":{"code":"feedback_gone","message":"feedback gone","details":{}}}`。其他反馈操作不接受幂等键。

**处理**　按[状态表](../design/2026-12-24-feedback.md#看进度)和 `OwnerFeedbackPatch`、`QueueFeedbackPatch`。一次 PATCH 可独立改 `task_id`。除此之外，变更状态、写决定、保存草稿、关联四种操作每次选一种。可空字段显式 null 清空。所有文字均按纯文本展示，关闭自动链接。后端不向外发送反馈。

- `status` 取 `asking` 或 `declined` 时必须且仅能给一种消息。`phrase` 须匹配[固定句式](feedback-phrases.json)的目标状态。所有者还可发 `text` 或 `send_draft:true`（可同传 `draft` 改后发送）。仅写 `draft` 保存待审文字，1–300 码点，不产生公开进展。状态变更清除未发草稿。提问和回答合计最多 10 句，提问时预留回答名额。原因、还是不行和再说一句不计入。再说一句在一条反馈的生命周期内共一次。
- `considering` 时所有者可单写 `decision`，`fix/decline/ask` 分别允许写入令牌转 `planned/declined/asking`。每次进入重新决定。`released` 必带网页 `fixed_in_commit` 或 App 正整数 `fixed_in_build`，按提交端选一种。退回清掉修复信息。
- `duplicate_of` 只指向更早、未结束、没有指向别人的反馈，不能形成链。后来的只展示 `linked`，看不到对方的任何资料。跟随、解绑详见设计。操作不合法为 422 `feedback_transition_invalid`、`feedback_duplicate_invalid` 或 `feedback_reply_limit`。
