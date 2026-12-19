# 接口约定与清单

> **状态**：v0.2（2026-12-19）。v0.2 写明了登录接口的位置、动作型请求的并发规则、冲突和撤回的返回。本文定约定和接口清单。完整的请求和返回结构写在 `openapi.yaml` 里，由后端在 B0 落地，之后以它为准。
> 字段定义见 [data-model.md](data-model.md)。

## 约定

| 事项 | 约定 |
|---|---|
| 基础路径 | `/api/v1`。例外：`/auth/*`、`/oauth/*`、`/mcp`、`/.well-known/*` 在根路径 |
| 格式 | JSON，`snake_case`。上传用 `multipart/form-data` |
| 网页鉴权 | 会话 cookie。所有非 `GET` 请求必须带 `X-TP-CSRF` 头，值来自 `GET /me` 返回的 `csrf_token`。唯一的例外是 `POST /auth/dev-login`，这时还没有会话 |
| AI 和脚本鉴权 | `Authorization: Bearer <令牌>`，令牌绑定在一个 AI 连接上 |
| 列表 | `{"items": [...], "next_cursor": "..."}`。没有下一页时 `next_cursor` 为 `null` |
| 局部修改 | `PATCH` 用 JSON Merge Patch：不写的字段不变，写 `null` 表示清空 |
| 并发 | 凡是修改已有实体的请求都必须带 `If-Match: "<version>"`：`PATCH`、`DELETE`，以及动作型的 `POST`（认领、放弃认领、标为已订、移动、归档等）。版本不对返回 409 |
| 改动组 | 每个写入的返回带 `X-Change-Set` 头，值是所在改动组的标识。请求里带同名的头，可以把多次写入归到一组 |
| 幂等 | `POST` 可以带 `Idempotency-Key`，24 小时内重复提交返回第一次的结果 |
| 时间 | 见 [技术方案 §4.8](../architecture.md) |

## 错误

```json
{ "error": { "code": "version_conflict", "message": "version conflict", "details": {} } }
```

- `message` 是英文小写短语，只给开发者看。前端按 `code` 显示中文。
- 内部错误的细节只进日志，不返回。

| 状态 | `code` | 什么时候 |
|---|---|---|
| 400 | `invalid_request` | 校验没过。`details.fields` 列出有问题的字段 |
| 401 | `unauthenticated` | 没登录，或令牌失效 |
| 403 | `forbidden` | 不是这本书的同行人，或 AI 连接的范围不够 |
| 403 | `human_only` | 这件事只能本人在网页上做 |
| 404 | `not_found` | 不存在，或者无权知道它存在 |
| 405 | `method_not_allowed` | 这个路径不支持这个方法。带 `Allow` 头 |
| 409 | `version_conflict` | 版本不对。`details.current` 是最新内容，其中的 `updated_by_member_id` 说明是谁刚改过 |
| 409 | `needs_second_approval` | 需要另一位同行人同意 |
| 409 | `book_archived` | 书已归档，只读 |
| 413 | `payload_too_large` | 请求体超过上限 |
| 422 | `rule_violation` | 违反业务规则，例如分摊金额合计不等于总额。`details.rule` 说明是哪一条。规则的名字是一个封闭的列表，以 `openapi.yaml` 里的枚举为准，前端按它做中文对照 |
| 429 | `rate_limited` | |
| 500 | `internal` | |
| 503 | `unavailable` | 服务暂时不可用，例如数据库连不上 |

AI 的写入被转为等确认时，返回 202，正文里有 `change_set_id` 和 `status: "held"`。

## 接口清单

标了里程碑的，表示在那个里程碑交付。B0 的 `openapi.yaml` 要把里程碑 1 的接口写全，其余的先列出路径。

### 登录与我（里程碑 1）

`/auth` 开头的四个接口在根路径，其余在 `/api/v1` 下。

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/auth/login` | 跳去 Nanako 登录。`return_to` 指定登录后回到哪 |
| GET | `/auth/callback` | 登录回调 |
| POST | `/auth/logout` | |
| POST | `/auth/dev-login` | 仅开发模式。传名字，直接登录 |
| GET | `/me` | 账号资料、`csrf_token` |
| GET | `/me/attention` | 和我有关的提醒，跨所有的书 |

### 旅书（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books` | 我的旅书。删除后 7 天内的书也在里面，带 `deleted_at`，可以从这里恢复。自己已经退出或被移除的书不在里面 |
| POST | `/books` | 开一本。可以用 `member_names`（字符串数组）同时带上同行人的名字。返回 201 和这本书 |
| GET | `/books/{book_id}` | 这本书的概览：书、同行人、每天的摘要、几个计数、定稿信息 |
| PATCH | `/books/{book_id}` | |
| POST | `/books/{book_id}/archive`、`/unarchive` | |
| POST | `/books/{book_id}/deletion` | 发起删除，带 `If-Match`。书上出现 `pending_deletion`，其他同行人收到一条提醒。书里只有一个人时直接生效。"一个人"指已经登录认领的同行人只有一位：还没登录的名字没法同意，不算。已经有一个请求时返回 422 `rule_violation`，`details.rule` 为 `already_requested`。返回这本书；直接生效时带 `deleted_at` |
| POST | `/books/{book_id}/deletion/approve` | 另一位同行人同意，带 `If-Match`。发起的人自己调用返回 409 `needs_second_approval`。返回这本书，带 `deleted_at` |
| DELETE | `/books/{book_id}/deletion` | 还没生效时是撤销请求，带 `If-Match`；已经删除的 7 天内是恢复，不带 `If-Match` |

### 同行人与邀请（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/members` | |
| POST | `/books/{book_id}/members` | 加一个名字 |
| PATCH | `/books/{book_id}/members/{member_id}` | 改名字 |
| POST | `/books/{book_id}/members/{member_id}/unclaim` | 解除认领，只能对自己 |
| POST | `/books/{book_id}/members/me/leave` | 退出，带 `If-Match`（自己的版本）。有没结清的余额也不阻止，提醒由前端做。返回自己（`status: "left"`）。之后这本书对自己返回 404 |
| POST | `/books/{book_id}/members/{member_id}/removal` | 发起移除，带 `If-Match`（这位同行人的版本）。这位同行人身上出现 `pending_removal`。`details.rule`：对自己发起是 `remove_self`；书里只剩两个同行人（含还没登录的名字）是 `two_members_left`；已经有一个请求是 `already_requested`，都是 422 `rule_violation`。返回这位同行人 |
| POST | `/books/{book_id}/members/{member_id}/removal/approve` | 第三位同行人同意，带 `If-Match`。发起的人调用返回 409 `needs_second_approval`，被移除的人调用返回 403 `forbidden`。返回这位同行人（`status: "removed"`） |
| DELETE | `/books/{book_id}/members/{member_id}/removal` | 撤销移除的请求，带 `If-Match`。任何同行人都可以撤销，包括被移除的人。返回这位同行人 |
| GET | `/books/{book_id}/invite` | 邀请链接的状态和地址 |
| PUT | `/books/{book_id}/invite` | 打开、关闭、换一个新链接。请求体：`enabled`，以及 `rotate: true` 表示换一个新链接。不带 `If-Match`，也不改变书的版本。返回 `InviteState` |
| GET | `/invites/{token}` | 不用登录。封面信息：标题、日期、谁邀请的、有哪些待认领的名字 |
| POST | `/invites/{token}/accept` | 认领一个名字（带 `member_id`），或者用账号的名字加入（不带）。不带 `If-Match`。已经是同行人时直接返回这本书。要认领的名字刚被别人认领了，返回 422 `rule_violation`，`details.rule` 为 `member_already_claimed` |

### 行程（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/days` | 每天的摘要 |
| GET | `/books/{book_id}/days/{date}` | 这一天的全部：日程项、路段、检查提示 |
| PATCH | `/books/{book_id}/days/{date}` | 城市、标题，带 `If-Match`（这一天的 `version`，从没改过为 0）。在改动组里是一条 `entity` 为 `day`、`entity_id` 为 `null`、带 `date` 的操作。配图用 `POST /books/{book_id}/photos` 换 |
| POST | `/books/{book_id}/items` | |
| GET PATCH DELETE | `/books/{book_id}/items/{item_id}` | |
| POST | `/books/{book_id}/items/{item_id}/move` | 挪到某一天、某一条之后 |
| PUT | `/books/{book_id}/legs` | 按两端的日程项写一个路段，有就改，没有就加。路段已经存在时要带 `If-Match` |
| PATCH DELETE | `/books/{book_id}/legs/{leg_id}` | |
| GET POST | `/books/{book_id}/bookings` | |
| PATCH DELETE | `/books/{book_id}/bookings/{booking_id}` | |
| POST | `/books/{book_id}/bookings/{booking_id}/claim`、`/unclaim`、`/mark-booked` | `mark-booked` 的请求体：`paid`（`Money`）、`confirmation_no`，都可以不带。里程碑 2 起可以带 `record_expense: true`，同时记一笔账 |

### 动态与回收站（里程碑 1）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/changes` | 改动组列表，新的在前。可以用 `status` 过滤，例如 `status=held` 只看等确认的。列表里每一组都带 `ops`，最多前 20 条；`op_count` 是总数，超出的用详情接口取 |
| GET | `/books/{book_id}/changes/{change_set_id}` | 一组改动的每一条 |
| POST | `/books/{book_id}/changes/{change_set_id}/revert` | 整组撤回，或者用 `op_ids` 只撤其中几条。返回逐条的结果，被跳过的写明原因 |
| POST | `/books/{book_id}/changes/{change_set_id}/confirm`、`/discard` | 让等确认的一组生效，或者丢弃。只能是这组改动所属的那个人，在网页上做：别的同行人调用返回 403 `forbidden`，AI 调用返回 403 `human_only` |
| GET | `/books/{book_id}/trash` | 最近 30 天删掉的东西，`TrashEntry` 的列表。别人的个人花费和别人看不到的附件不在里面 |
| POST | `/books/{book_id}/trash/{trash_id}/restore` | 恢复回收站里的一条。`trash_id` 是这一次删除的标识，不是那条内容的标识，所以旧页面不会误恢复后来的另一次删除。我看不到的那几种返回 404 |

### 账本（里程碑 2）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET POST | `/books/{book_id}/expenses` | 列表新的在前，分页：`limit`（默认 50，最多 200）、`cursor`（上一页的 `next_cursor`）。可以用 `date`、`category`、`member_id`（付了钱或者分摊到的人）、`item_id`、`tax_refund`（`any` 或某个状态）筛选。别人的个人花费不出现在列表里。新建时只有 `amount` 必填，其余的默认值：`date` 是目的地的今天，`payers` 是我，`split` 是所有人均分 |
| GET PATCH DELETE | `/books/{book_id}/expenses/{expense_id}` | |
| GET | `/books/{book_id}/balances` | `BalanceSummary`：每个人的余额、我的应收应付、下一笔建议谁付 |
| GET | `/books/{book_id}/settlement` | `Settlement`：建议的转账，加已经标记的转账 |
| POST | `/books/{book_id}/transfers` | 标为已转。请求体：`from_member_id`、`to_member_id`、`amount`。只能由付款人本人标；付款的是还没登录的名字时，任何同行人都可以替这个名字标。收款的是还没登录的名字时，直接成为 `confirmed` |
| POST | `/books/{book_id}/transfers/{transfer_id}/confirm` | 确认收到，带 `If-Match`。只能收款人本人在网页上做：别人调用返回 403 `forbidden`，AI 调用返回 403 `human_only` |
| DELETE | `/books/{book_id}/transfers/{transfer_id}` | 撤销一条还没被确认的"已转"，带 `If-Match`。只能付款人本人 |
| GET | `/books/{book_id}/rates` | `RateTable` |
| PUT | `/books/{book_id}/rates/{currency}` | 约定或修改一种货币的汇率。请求体：`rate`。已经有的要带 `If-Match`。改了之后全书重算 |
| GET | `/books/{book_id}/budget` | `Budget`：预算和实际，按天、按类别、按人 |
| GET | `/books/{book_id}/tax-refunds` | `TaxRefundOverview`：退税清单，按护照分组，三个合计。推进一笔的状态用 `PATCH` 那笔账的 `tax_refund` |
| GET | `/books/{book_id}/expenses.csv` | 导出明细。`text/csv; charset=utf-8`，开头带 BOM，`Content-Disposition: attachment`。一行一笔，按日期从早到晚；别人的个人花费不导出，自己的导出。列名是固定的英文键：`date`、`description`、`category`、`amount`（原币，十进制字符串）、`currency`、`paid_by`（付款人在书里的名字，空格分隔）、`split`（`split.mode`）、`shared_with`（分摊到的人的名字）、`effective`（结算货币的实际花费，换算不了时为空）、`settle_currency`、`tax_refund`（退税状态，没有为空） |

### AI 连接与历史（里程碑 3）

"只能本人"指本人在网页上做：AI 调用返回 403 `human_only`。

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/me/ai-connections` | 我自己的 `AIConnection` 列表，新连的在前。只能本人 |
| PATCH | `/me/ai-connections/{connection_id}` | 改范围和开关，带 `If-Match`。请求体是下面任意几项：`book_ids`（只能是我在的书，否则 400）、`access`、`can_create_books`、`hold_changes`。返回改好的 `AIConnection`。只能本人 |
| DELETE | `/me/ai-connections/{connection_id}` | 断开，带 `If-Match`。立刻生效，发出的令牌马上失效，不能撤回。返回 204。之前的改动组不受影响。只能本人 |
| GET | `/books/{book_id}/snapshots` | 各版，新的在前，见 `SnapshotList` |
| POST | `/books/{book_id}/snapshots` | 存一版。请求体：`name`（1–40 字），`final`（可选，为 `true` 时同时设为定稿，`kind` 为 `final`，这时 `name` 可以不写）。返回 201 和这一版。存一版不改书的内容，不产生改动组。带 `final: true` 只能本人 |
| POST | `/books/{book_id}/snapshots/{snapshot_id}/set-final` | 设为定稿。不带 `If-Match`，已经是定稿时原样返回。返回这一版。只能本人 |
| GET | `/books/{book_id}/compare` | `CompareResult`。参数：`from`（快照标识，不写时用当前定稿，没有定稿用最早的一版）、`to`（快照标识或 `now`，默认 `now`）、`via_ai_only`（`true` 时 `sections` 只留经 AI 的差别）。找不到那一版返回 404 |
| POST | `/books/{book_id}/snapshots/{snapshot_id}/restore` | 整版恢复。请求体：`scopes`，非空，取值 `itinerary`（日程项、路段和每一天自己的城市、标题、配图）、`bookings`、`ledger`、`pages`；产品默认前端只勾前三个。先自动存一版 `auto_restore`，再把选中范围里和那一版的每一处差别改回去，作为一个改动组，已结清的账跳过。返回 `RestoreResult`，带 `X-Change-Set`。只能本人 |
| POST | `/books/{book_id}/compare/restore` | 恢复对比里的一处或一组（AI 也可以，对应 `restore_change`）。请求体：`from`（快照标识），`entries`（数组，每项 `id` 是 `CompareEntry.id`，`version` 是当时看到的 `now_version`，可以为 `null`）。按 `from` 那一版把这几处改回去，作为一个改动组。`version` 和现在不同的跳过，原因 `changed_since`。返回 `RestoreResult` |

恢复和撤回一样是新的改动组：要反悔，就撤回它（`POST …/changes/{change_set_id}/revert`）。

**里程碑 3 改了一个里程碑 1 的返回**：`POST /books/{book_id}/changes/{change_set_id}/confirm` 现在返回 `ConfirmResult`（逐条的结果，跳过的写明原因），不再直接返回 `ChangeSet`。确认时每一条都带版本检查：AI 读到之后被别人改过的那一条跳过。`discard` 的返回不变。

MCP 服务在 `/mcp`，授权相关的端点在 `/oauth` 和 `/.well-known` 下，按 MCP 规范来。工具见 [mcp-tools.md](mcp-tools.md)。

### 附件、待整理、配图（里程碑 4）

附件只有图片和 PDF（`image/jpeg` `image/png` `image/webp` `image/gif` `image/heic` `image/heif` `application/pdf`），单个不超过 20 MB。SVG 不收。类型不对返回 422 `rule_violation`，`details.rule` 为 `unsupported_file_type`；太大返回 413 `payload_too_large`。别人看不到的附件（别人的待整理、别人个人花费的小票），对我一律是 404，在列表、动态和回收站里也不出现。

| 方法 | 路径 | 作用 |
|---|---|---|
| POST | `/books/{book_id}/attachments` | 上传，`multipart/form-data`，字段见 `AttachmentUpload`。不带 `target_type` 就进我的待整理。返回 201 和 `Attachment`，带 `X-Change-Set`；请求带 `X-Change-Set` 可以把一次选的几张归到同一组，一次撤回 |
| GET | `/books/{book_id}/attachments` | **新增（里程碑 4 前端提出）**：某一条内容上挂的附件，`target_type`、`target_id` 两个参数都必填。`Booking` 没有 `attachment_ids`，挂在预订上的凭证只能这样取；账和日程项也用它，一次取全。按上传先后排。返回 `{"items": [Attachment], "next_cursor": null}` |
| GET | `/books/{book_id}/inbox` | 我的待整理，`InboxList`，新的在前。只有自己的 |
| GET DELETE | `/books/{book_id}/attachments/{attachment_id}` | `DELETE` 带 `If-Match`，进回收站，返回 204 和 `X-Change-Set`。删的是某一条的主配图时，同一组里把那一条的配图字段清空 |
| GET | `/books/{book_id}/attachments/{attachment_id}/content`、`/thumb` | 文件本身和缩略图，过权限检查，靠会话 cookie。返回文件的字节，`Content-Type` 是文件的类型，`Cache-Control: private`。PDF 的缩略图是第一页的图片。网页不把这两个地址直接放进 `<img src>` 给别人，也没有可以猜到的公开地址 |
| POST | `/books/{book_id}/attachments/{attachment_id}/file` | 归档到某笔账、某个预订或某条日程。带 `If-Match`（附件的版本）。请求体 `FileAttachment`。归到账上 `role` 变成 `receipt`，其余变成 `voucher`。配图不能归档（422，`details.rule` 为 `not_filable`）。可以带 `X-Change-Set`，例如"从这张图记一笔"：先建账，再把图归到这笔账上，同一组撤回 |
| POST | `/books/{book_id}/photos` | 加配图或换配图，`multipart/form-data`，字段见 `PhotoUpload`。带 `If-Match`：那一天、那一条或这本书的版本。没有来源返回 400 `invalid_request`（`details.fields` 里有 `source_name` 或 `source_url`）。AI 生成的图放到住宿或景点的日程项上，返回 422，`details.rule` 为 `ai_photo_on_place`。成功后同一组里：新建这张配图，把目标的配图字段（`Day.photo_id`、`Item.cover_photo_id`、`Book.cover_photo_id`）指向它（分别是一条 `day`、`item`、`book` 的 `update` 操作），原来的那张进回收站。返回 201 和 `Attachment` |
| GET | `/rules/{country}` | 规则资料：退税门槛、订票开售时间、核实日期、来源。（前端里程碑 4 没有用它：退税页的规则说明目前写在前端 `pages/tax-refunds/rules.ts` 里，等这个接口有了再换） |

### 旅书阅读、页面、分享、导出（里程碑 5）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/books/{book_id}/pages` | 所有自由页面，`{"items": [Page], "next_cursor": null}`，按 `sort` 排好。包括 `kind` 为 `original` 的原文页 |
| POST | `/books/{book_id}/pages` | 请求体：`title`（必填）、`body_md`（不填为空字符串）、`pinned_date`（可空，要在旅行日期内）。新页面放在最后，`kind` 为 `page`。返回 201 和 `Page` |
| GET PATCH DELETE | `/books/{book_id}/pages/{page_id}` | `PATCH` 可改 `title`、`body_md`、`pinned_date`，带 `If-Match`。`DELETE` 带 `If-Match`，返回 204，页面进回收站 |
| POST | `/books/{book_id}/pages/{page_id}/move` | **里程碑 5 新增。**调整页面顺序，和日程项的移动一样：请求体 `after_page_id`（放到哪一页后面，`null` 表示放到最前），带 `If-Match`。返回 `Page` |
| GET | `/books/{book_id}/journal/{date}` | `DayJournal`：这一天所有人的手记。日期不在旅行范围内返回 404 |
| PUT | `/books/{book_id}/journal/{date}` | 写**本人**的这一天，请求体只有 `body_md`，没有办法指定别人。本人这天已经有手记时必须带 `If-Match`（那条手记的版本），没带或者版本不对都返回 409 `version_conflict`，`details.current` 是本人现在的那条；还没有时不带。`body_md` 为 `null` 或空字符串表示删掉本人这一天的手记。返回 `DayJournal`，有改动时带 `X-Change-Set`（`ops` 的 `entity` 为 `journal`），可以撤回 |
| GET | `/books/{book_id}/share` | `ShareSettings` |
| PUT | `/books/{book_id}/share` | 只能本人在网页上做，AI 返回 403 `human_only`。请求体（都可以不带，不带的不变）：`enabled`、`mode`、`expires_on`、`include`（按键合并，只写要改的几项）、`rotate: true`（换一个新 token，旧链接马上失效）。必须带 `If-Match`（`ShareSettings.version`，从没保存过为 0），版本不对返回 409，`details.current` 是最新的 `ShareSettings`。`mode` 设为 `final` 而书没有定稿时返回 422 `rule_violation`，`details.rule` 为 `no_final`。返回 `ShareSettings`。不改变书的版本，不进改动组。书归档后仍然可以改（随时能把链接收回） |
| GET | `/public/books/{token}` | 不用登录，不看 cookie，不要 CSRF。返回 `PublicBook`，由服务端按白名单拼出来。链接关了、换过、过了 `expires_on`、从来不存在，一律返回同样的 404 `not_found`，正文完全一样。响应带 `X-Robots-Tag: noindex` 和 `Cache-Control: no-store`；`/s/*` 页面本身也要带 `X-Robots-Tag: noindex`（前端另外在页面里加 `<meta name="robots" content="noindex">`）。`mode` 为 `final` 时内容是定稿那一版 |
| GET | `/public/books/{token}/photos/{photo_id}` | **里程碑 5 新增。**只读链接里的配图文件，只对此刻出现在这本 `PublicBook` 里的配图有效（`include` 改了、链接关了，马上 404），其余 404。不用登录；`Content-Type` 是图片的类型，带 `X-Robots-Tag: noindex` |
| GET | `/books/{book_id}/export` | 文件下载，用 `Content-Disposition: attachment`，文件名用 `filename*=UTF-8''<书名>.<扩展名>`。`format=markdown`：`text/markdown; charset=utf-8`，每一天的安排、挂在那天的页面和手记、其余的自由页面，排版由服务端定（标题用书里的文字和日期）。`format=archive`：`application/zip`，里面是 `book.json`（`export_version: 1`、`exported_at`、`book`、`members`、`days`、`items`、`legs`、`bookings`、`expenses`、`rates`、`transfers`、`pages`、`journals`、`attachments`）和 `attachments/` 下的文件（`attachments/<attachment_id>-<文件名>`，文件名里的 `/` `\` 换成 `_`；`book.json` 的 `attachments` 是同一批的 `Attachment`）。两种都只含本人能看到的内容：别人的个人花费和小票、别人的待整理不在里面，我自己的待整理在里面。`format` 不对返回 400 |
