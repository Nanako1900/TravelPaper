# 数据模型

> **状态**：v0.2（2026-12-19）。v0.2 补了前端在实现时发现的缺口：谁最后改的、接口的组合结构、某一天的版本、提醒和改动组不带中文句子。这是前后端共享的字段定义。`openapi.yaml` 落地之后，以它为准，本文保留为说明。
> 字段名用 `snake_case`。标 `计算` 的字段由服务端算出，只读。

## 通用约定

| 约定 | 内容 |
|---|---|
| 标识 | 字符串，UUID v7 |
| 公共字段 | 每个可改的实体都有 `id`、`book_id`、`version`（整数，从 1 起，每次修改加一）、`created_at`、`updated_at`、`updated_by_member_id`（最后是谁改的，冲突时用来告诉用户） |
| 语言 | 服务端不生成中文句子。需要一句话的地方，服务端给出种类和数据，由前端拼成句子。用户自己写的文字原样返回 |
| 金额 `Money` | `{"amount": 13200, "currency": "JPY"}`。`amount` 是最小货币单位的整数 |
| 金额区间 `MoneyRange` | `{"min": 210000, "max": 250000, "currency": "JPY"}`。`min` 等于 `max` 表示一个确定的数 |
| 日期 | `YYYY-MM-DD`，按书的时区 |
| 时刻 | `HH:MM`，24 小时制，按书的时区 |
| 时间戳 | RFC 3339，UTC |
| 空值 | 没有就是 `null`，不用空字符串 |

## 账号 `User`

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | 标识 | |
| `display_name` | 字符串 | 来自 Nanako |
| `avatar_url` | 字符串，可空 | |

## 旅书 `Book`

| 字段 | 类型 | 说明 |
|---|---|---|
| `title` | 字符串，1–80 字 | |
| `start_date` `end_date` | 日期 | 含首尾 |
| `timezone` | 字符串 | IANA 名称，例如 `Asia/Tokyo` |
| `local_currency` | 币种 | 记账时的默认币种 |
| `settle_currency` | 币种 | 结算货币 |
| `cover_photo_id` | 标识，可空 | 封面配图 |
| `archived` | 布尔 | 归档后只读 |
| `phase` | 计算：`before` `during` `after` | 按日期和时区算 |
| `baseline` | 计算，可空 | 当前定稿：`snapshot_id`、`set_at`、`set_by_member_id`、`changes_since`、`ai_changes_since`、`highlights`（定稿之后最近的至多 3 个改动组：`change_set_id`、`actor`、`summary`、`op_count`）。里程碑 3 明确：`set_at`、`set_by_member_id` 是这一版被设为定稿的时间和人；`changes_since` 等于"定稿和现在"对比的 `summary.total`，`ai_changes_since` 等于其中的 `summary.via_ai`。没有定稿时为 `null` |
| `me` | 计算 | 当前登录的人在这本书里的 `member_id` |
| `pending_deletion` | 可空 | 有人发起了删除、还在等另一个人同意时：`requested_by_member_id`、`requested_at` |
| `deleted_at` | 可空 | 已删除、还在 7 天恢复期内的书才有。只出现在"我的旅书"里 |

## 同行人 `Member`

| 字段 | 类型 | 说明 |
|---|---|---|
| `name` | 字符串，1–20 字 | 在这本书里显示的名字 |
| `claimed` | 布尔 | 有没有连着账号 |
| `status` | `active` `left` `removed` | |
| `color` | 整数 | 头像底色的序号，服务端按加入顺序分配 |
| `avatar_url` | 字符串，可空 | 来自账号 |
| `order` | 整数 | 加入的先后，分摊余数时用 |
| `pending_removal` | 可空 | 有人发起了移除这位同行人、还在等另一个人同意时：`requested_by_member_id`、`requested_at` |

## 某一天 `Day`

日期由书的起止日期决定，不需要创建。

| 字段 | 类型 | 说明 |
|---|---|---|
| `date` | 日期 | |
| `version` | 整数 | 从没改过的那天是 0。修改时带上 |
| `updated_by_member_id` | 标识，可空 | 最后是谁改的；从没改过（`version` 为 0）为 `null` |
| `city` | 字符串，可空 | |
| `title` | 字符串，可空 | 例如"雾川一日游" |
| `stay_item_id` | 计算，可空 | 当晚的住处 |
| `drift` | 计算 | 这一天和定稿相比有几处不同：等于"定稿和现在"对比里这一天那一节的条数。没有定稿时为 0 |
| `photo_id` | 标识，可空 | 这一天的配图。和城市、标题一样是这一天自己的字段：换配图在改动组里是一条 `entity` 为 `day` 的操作 |

## 日程项 `Item`

| 字段 | 类型 | 说明 |
|---|---|---|
| `date` | 日期 | |
| `sort` | 字符串 | 同一天内的排序键。顺序完全由它决定，接口按它排好返回。新建时服务端按时刻放到合适的位置，没有时刻的放到当天最后；之后改时刻不会自动挪动，要挪用移动接口。客户端不解析它 |
| `time` | 对象 | `kind`：`exact`（`start`）、`range`（`start`、`end`）、`period`（`label`，如"上午"）、`none` |
| `title` | 字符串，1–80 字 | |
| `type` | `transport` `stay` `food` `sight` `shop` `other` | |
| `note` | 字符串，可空，最多 2000 字 | |
| `links` | 数组 | `{label, url}`，只允许 `http`、`https` |
| `place` | 对象，可空 | `name`、`address`、`maps_url` |
| `estimate` | `MoneyRange`，可空 | |
| `estimate_per_person` | 布尔 | 估价是每人的还是合计的 |
| `participant_ids` | 标识数组 | 空数组表示所有人 |
| `needs_booking` | 布尔 | 为真时会出现在预订清单里 |
| `highlight` | 布尔 | 重点日程，时间线里显示配图 |
| `transport` | 对象，可空 | 仅长途交通，见下 |
| `stay` | 对象，可空 | 仅住宿，见下 |
| `cover_photo_id` | 标识，可空 | |
| `booking_id` | 计算，可空 | 对应的预订项 |
| `attachment_ids` | 计算 | 挂在这条上的凭证 |

**长途交通 `transport`**

| 字段 | 说明 |
|---|---|
| `from` `to` | 起点和终点的站名 |
| `service` | 车种，例如 `Nozomi` |
| `number` | 班次，可空 |
| `depart_time` `arrive_time` | 时刻，可空 |
| `seat_class` | 座位种类，可空 |
| `pax` | 人数 |
| `fare` | `Money`，每人票价，可空 |
| `booking_rule` | 规则资料里的键，例如 `jp.smartex`，可空 |
| `reservation_no` `seats` `pickup` | 订好之后填：预约号、车厢座位、取票方式 |

**住宿 `stay`**

一条住宿日程项挂在入住那天，覆盖若干晚。

| 字段 | 说明 |
|---|---|
| `check_in_date` `check_out_date` | 日期 |
| `check_in_time` `check_out_time` | 时刻，可空 |
| `room` `guests` | 房型、人数，可空 |
| `confirmation_no` | 确认号，可空 |

## 路段 `Leg`

相邻两条日程项之间怎么走。

| 字段 | 类型 | 说明 |
|---|---|---|
| `date` | 日期 | |
| `from_item_id` `to_item_id` | 标识，可空 | 为空表示当晚的住处 |
| `mode` | `walk` `subway` `jr` `shinkansen` `bus` `taxi` `other` | |
| `minutes` | 整数，可空 | |
| `cost` | `Money`，可空 | |
| `cost_per_person` | 布尔 | |
| `note` | 字符串，可空 | 坐哪条线，哪站换乘 |
| `maps_url` | 字符串，可空 | 不填时服务端按两端的地点生成 |

## 预订项 `Booking`

| 字段 | 类型 | 说明 |
|---|---|---|
| `title` | 字符串 | |
| `item_id` | 标识，可空 | 对应的日程项 |
| `assignee_member_id` | 标识，可空 | 为空表示没人认领 |
| `due_date` | 日期，可空 | 最晚哪天订 |
| `status` | `todo` `booked` `dropped` | |
| `paid` | `Money`，可空 | 实付 |
| `free_cancel_until` | 日期，可空 | |
| `confirmation_no` | 字符串，可空 | |
| `note` | 字符串，可空 | |
| `expense_id` | 标识，可空 | 记到账本后的那笔账 |

## 一笔账 `Expense`

| 字段 | 类型 | 说明 |
|---|---|---|
| `date` | 日期 | |
| `description` | 字符串，可空 | |
| `category` | 同 `Item.type` | |
| `amount` | `Money` | 原币金额 |
| `charged` | `Money`，可空 | 实际扣款，币种必须是结算货币 |
| `payers` | 数组 | `{member_id, amount}`，原币，合计等于 `amount`。通常只有一项 |
| `split` | 对象 | `mode`：`equal`、`subset`、`shares`、`exact`、`personal`；`parts`：`{member_id, shares?, amount?}` |
| `item_id` `booking_id` | 标识，可空 | |
| `tax_refund` | 对象，可空 | 见下 |
| `effective` | 计算，`Money`，可空 | 换算并减去已到账退税之后的实际花费，结算货币。用到的币种还没有约定汇率、又没填实际扣款时为 `null`，这笔账不计入余额 |
| `attachment_ids` | 计算 | 小票 |

`split.mode` 为 `personal` 时，这笔账只有付款人自己能看到。

**退税 `tax_refund`**

| 字段 | 说明 |
|---|---|
| `status` | `pending_customs`（待出境确认）、`customs_confirmed`（等退款）、`refunded`（已到账）、`failed`（没退成） |
| `passport_member_id` | 用谁的护照 |
| `store` `purchase_date` | 店名和购买日 |
| `tax_rate` | 十进制字符串，`"0.10"` 或 `"0.08"` |
| `tax_included` | `Money`，含税金额 |
| `estimated_refund` | `Money` |
| `refunded` | `Money`，可空，实际到账 |
| `refund_method` | 字符串，可空 |
| `hints` | 计算，数组。按规则资料给出的提示，不带句子。每项有 `kind`：`below_threshold`（同店同日没到门槛，带 `store_day_total`、`shortfall`，都是不含税的 `Money`）、`leave_by`（最晚哪天出境，带 `date`）、`consumable`（吃掉用掉的不能退） |

不退税的账，`tax_refund` 为 `null`。

## 汇率 `Rate`

| 字段 | 说明 |
|---|---|
| `currency` | 外币 |
| `rate` | 十进制字符串。1 单位外币折合多少结算货币 |
| `version` | 整数 |
| `updated_by_member_id` `updated_at` | 谁在什么时候改的 |

## 余额 `Balance`（计算）

| 字段 | 说明 |
|---|---|
| `member_id` | |
| `paid` `owed` `net` | `Money`，结算货币。`net` 为正表示应收 |
| `pending_refunds` | `Money`，还在路上的退税 |

## 转账 `Transfer`

建议的转账是算出来的，不存。有人点了"标为已转"才生成一条记录。

| 字段 | 说明 |
|---|---|
| `from_member_id` `to_member_id` | |
| `amount` | `Money`，结算货币 |
| `status` | `suggested`（未存）、`sent`、`confirmed` |
| `id` | `suggested` 时为 `null` |
| `version` | 存下来的转账才有，确认和撤销时带上 |

## 附件 `Attachment`

| 字段 | 类型 | 说明 |
|---|---|---|
| `role` | `inbox` `voucher` `receipt` `photo` | 待整理、凭证、小票、配图 |
| `mime` `size` `filename` | | |
| `taken_at` | 时间戳，可空 | 拍的时间。服务端优先读图片自带的拍摄时间，没有时用上传时的 `taken_at` 字段 |
| `uploaded_by_member_id` | 标识 | |
| `visibility` | 计算：`book` `private` | 待整理和个人花费的小票是 `private`。按现在挂在哪里算：一笔账改成个人花费，它的小票随之变成 `private` |
| `target` | 对象，可空 | `{type, id}`，`type`：`expense` `booking` `item` `day` `book`。`day` 的 `id` 是日期 `YYYY-MM-DD`，`book` 的 `id` 是书的标识。待整理为 `null` |
| `photo` | 对象，仅配图 | `source_name`（必填，1–80 字）、`source_url`（`origin` 为 `external` 时必填，只允许 `http`、`https`）、`origin`（`external` `own` `ai_generated`）、`author`（可空，最多 80 字）、`license`（可空，最多 80 字）。网页在图下方的小字里显示类型、来源（有网址时可点）、作者、许可 |
| `urls` | 计算 | `content`、`thumb`：`/api/v1/books/{book_id}/attachments/{id}/content` 和 `/thumb`，读取都过权限检查 |

谁能看到：待整理里的只有上传的人；挂在个人花费上的只有那笔账的主人（那笔账进了回收站也一样）；其余同行人都能看到。看不到的，对这个人来说不存在（404，列表、动态、回收站、对比、导出、只读链接里都没有）。

## 页面 `Page` 与手记 `Journal`

| 实体 | 字段 |
|---|---|
| `Page` | `title`、`body_md`、`sort`、`kind`（`page` 或 `original`，后者是贴进来的原文）、`pinned_date`（可空，挂到某一天）、`updated_by_member_id` |
| `Journal` | `member_id`、`date`、`body_md`。只有本人能写 |

里程碑 5 补充：

- 两者都有公共字段（`id`、`version`、`updated_by_member_id` 等），改和删要带 `If-Match`。
- `Page.title` 1–80 字；`Page.body_md` 最多 20000 字；`Journal.body_md` 1–5000 字。字数按 Unicode 码点算。
- `body_md` 是 Markdown 的一个子集：`#`～`###` 标题、段落、`-` / `1.` 列表、`**加粗**`、`[文字](链接)`、表格（`| a | b |` 加分隔行）、`>` 引用。**不是 HTML**：服务端原样存、原样返回，不做转换；前端按子集解析，里面的 HTML 标签一律当文字显示。链接只认 `http`、`https`，别的协议只显示文字。
- `Page.sort` 和 `Item.sort` 一样不透明，接口按它排好返回；新建的页面放在最后，挪动用移动接口。
- 每人每天至多一条 `Journal`。`updated_by_member_id` 总是本人（本人的 AI 也算本人）。
- 页面删除后进回收站（`TrashEntry.entity` 为 `page`）。手记删除不进回收站，可以从动态里撤回。

## 改动组 `ChangeSet`

| 字段 | 说明 |
|---|---|
| `id` `book_id` `created_at` | 改动组写下之后不再修改，所以没有 `version`。只有 `status` 会变 |
| `actor` | `member_id`、`via`（`web` `mcp`）、`ai_connection_id`、`client_name` |
| `summary` | AI 用 `describe_change` 写的一句说明，原样返回。网页的单次保存为 `null`，由前端按 `ops` 拼出一句话 |
| `status` | `applied` `held` `reverted` `partially_reverted` `discarded` |
| `op_count` | 操作条数 |
| `pre_snapshot_id` | 这组改动之前自动存的快照，可空 |
| `ops` | 数组：`id`、`entity`（单数：`book` `member` `day` `item` `leg` `booking` `expense` `transfer` `rate` `page` `attachment` `journal`，`journal` 自里程碑 5）、`entity_id`（`day` 没有标识，为 `null`）、`date`（`day` 和 `journal` 有，是哪一天；手记没有标题，网页用日期称呼它，例如"改了 12/29 的手记"；其余没有这个字段）、`action`（`create` `update` `delete` `move`）、`title`（那条内容自己的标题，用户写的原文；没有标题的内容，例如路段，为 `null`）、`fields`（`{name, before, after}`）、`reverted` |

## 快照 `Snapshot`

| 字段 | 说明 |
|---|---|
| `id` `book_id` `created_at` | 快照不可修改，没有 `version`。下面两个 `final_set_*` 和 `is_current_final` 例外，随设定稿变化 |
| `kind` | `auto_ai` `auto_daily` `auto_restore` `auto_import` `manual` `final`（存的时候就设为定稿） |
| `name` | 手动存的是用户起的名字，1–40 字。自动存的为 `null`；`final` 可以不起名字，也为 `null`。为 `null` 时由前端按 `kind`、时间和人拼出名字 |
| `created_by_member_id` | 可空。`auto_ai`：是谁的 AI 改的；`auto_restore`：谁点的整版恢复；`manual` `final`：谁存的；`auto_daily` `auto_import`：`null` |
| `change_set_id` | `auto_ai` 时，紧接着的那个改动组 |
| `is_current_final` | 是不是当前的定稿。一本书同一时间只有一个 |
| `final_set_at` `final_set_by_member_id` | 里程碑 3 新增。最近一次被设为定稿的时间和人；从没当过定稿为 `null`。已经不是当前定稿的，靠它显示"以前的定稿" |
| `diff_to_now` | 计算。和现在相比有几处不同，等于这一版和现在对比的 `summary.total` |
| 内容 | 不在接口里返回。整本书的行程、路段、每一天自己的字段（城市、标题、配图）、预订、账、页面，附件只记引用（技术方案 §4.5）。手记、汇率、转账不在快照里 |

## 对比结果 `CompareResult`（计算）

里程碑 3 重写了这一节：去掉了带句子的 `label` 和含义不清的 `count`，给每一处加了稳定的标识，余额影响挪到账本那一节。

两份内容按实体标识逐个比：只在后一份里有的是 `add`，只在前一份里有的是 `remove`，两边都有但内容不同的是 `modify`；只有日期或顺序变了的是 `move`。不比的字段：`id` `book_id` `version` `created_at` `updated_at` `updated_by_member_id` 和计算字段（`booking_id` `attachment_ids` `effective`）。别人的个人花费在两边都看不见，不出现在对比里，也不计入任何数字。

| 字段 | 说明 |
|---|---|
| `from` | 快照标识 |
| `to` | 快照标识，或 `now` |
| `summary` | `total`（全部差别的条数）、`via_ai`（其中造成它的改动组是经 AI 的条数）、`by_category`：键为 `items` `legs` `days` `bookings` `ledger` `pages`，值是各有几条。`via_ai_only` 过滤时 `summary` 仍按全部算 |
| `sections` | 数组，先按日期从早到晚，再是 `bookings` `ledger` `pages`。没有差别的节不出现。每节：`key`（日期，或和 `kind` 相同）、`kind`（`day` `bookings` `ledger` `pages`）、`entries`、`balance_effects`（只有 `ledger` 有，其余为 `null`） |
| `entries[]` | `CompareEntry`，见下 |
| `balance_effects[]` | 从 `from` 到 `to`，每个人的净额变了多少：`member_id`、`delta`（`Money`，结算货币，正数表示应收变多）。没变的人不列 |
| `change_sets` | 数组。`entries` 里提到的改动组：`id`、`actor`、`summary`（AI 写的原样返回，网页保存为 `null`）、`created_at`，新的在前。给"恢复这一组"用 |

**一处差别 `CompareEntry`**

| 字段 | 说明 |
|---|---|
| `id` | 稳定的标识：`<entity>:<entity_id>`，`day` 是 `day:<日期>`。同一个东西在任何一次对比里都是同一个标识，恢复时传回 |
| `entity` | `item` `leg` `day`（这一天自己的城市、标题、配图） `booking` `expense` `page` |
| `entity_id` | `day` 为 `null` |
| `date` | 行程和路段属于哪一天（删掉的，是它原来那天）；预订、账、页面为 `null` |
| `kind` | `add` `remove` `modify` `move` |
| `title` | 那条内容自己的标题，用户写的原文（新的一边，删掉的用旧的）；路段等没有标题的为 `null` |
| `fields` | `modify` `move`：`{name, before, after}`，`before` 是 `from` 一边。`add` `remove` 为空数组。`sort` 是不透明的排序键，只表示顺序变了 |
| `change_set_id` `actor` | `from` 之后、`to` 之前，最后一个动过这条内容的改动组和它的行动者；不知道时都为 `null` |
| `now_version` | `to` 为 `now` 时，这条内容现在的 `version`，恢复时原样传回做版本检查；现在已经没有了，或者 `to` 不是 `now`，为 `null` |

## AI 连接 `AIConnection`

只属于授权它的那个人，别人看不到，也改不了。

| 字段 | 说明 |
|---|---|
| `id` | |
| `version` | 里程碑 3 新增。整数，每次修改加一。改和断开时带 `If-Match` |
| `client_name` | 客户端的名字，客户端自己报的，原样返回 |
| `created_at` | 里程碑 3 新增。什么时候连上的（同意授权的时间） |
| `book_ids` | 能碰哪几本书。只能是本人在的书 |
| `access` | `read` `write` |
| `can_create_books` | 布尔 |
| `hold_changes` | 布尔，改动先等本人确认。默认 `false` |
| `last_used_at` | 时间戳，可空。从没用过为 `null` |

## 只读链接 `ShareLink`

里程碑 5 起，接口里的形状是下面组合结构里的 `ShareSettings`。和 v0.2 相比：`expires_at` 改为 `expires_on`（日期），`include` 加了 `journals`，加了 `url`、`version`、`updated_at`、`updated_by_member_id`。

| 字段 | 说明 |
|---|---|
| `enabled` `token` `expires_on` | `expires_on` 是链接还能打开的最后一天（书的时区），可空 |
| `mode` | `live`（跟着现在走）、`final`（停在定稿） |
| `include` | `stay_names`、`external_photos`、`journals`、`ledger`、`tax_refunds`，都默认 `false` |

## 提醒 `Attention`（计算）

| 字段 | 说明 |
|---|---|
| `kind` | `booking_due`、`free_cancel_due`、`sale_opens`、`transfer_to_confirm`、`expense_changed`、`held_change_set`、`approval_needed`（有一个删除旅书或移除同行人的请求等我同意）、`restored`、`final_set` |
| `target` | `{book_id, type, id}`。`type`：`booking` `item` `transfer` `expense` `change_set` `snapshot` `book` `member`。`approval_needed` 的目标是要删除的书（`book`，`subject` 是书名）或要移除的同行人（`member`，`subject` 是这个人在书里的名字），`actor_member_id` 是发起的人。跳到哪个页面由前端决定 |
| `subject` | 相关那条内容的标题，用户写的原文，可空 |
| `date` | 相关的日期，例如最晚哪天订，可空 |
| `actor_member_id` | 是谁引起的，可空 |

提醒不带现成的句子，句子由前端按 `kind` 拼。

## 组合结构

几个接口返回的是多个实体的组合。

| 结构 | 用在 | 内容 |
|---|---|---|
| `Me` | `GET /me` | `User` 的字段，加 `csrf_token` |
| `BookListEntry` | `GET /books` 的每一项 | `Book` 的字段，加 `members`（每人只带 `id`、`name`、`color`、`claimed`、`avatar_url`） |
| `BookOverview` | `GET /books/{book_id}` | `book`、`members`、`days`（`DaySummary` 的数组）、`counts`：`inbox`（我自己的待整理）、`bookings_todo`、`bookings_total` |
| `DaySummary` | 每天的摘要 | `Day` 的字段，加 `stay_title`（当晚住处的标题，可空）、`item_count` |
| `DayDetail` | `GET /books/{book_id}/days/{date}` | `day`（`DaySummary`）、`items`、`legs`、`checks`（`DayCheck` 的数组） |
| `DayCheck` | 单日的检查提示 | `kind`：`tight_connection`（上一项结束加路上的时间晚于下一项开始）、`long_transit`（当天路上合计超过 3 小时）、`late_return`（回住处很晚）；`item_id`（可空）；`minutes`（可空，超出或合计的分钟数） |
| `InviteState` | `GET`、`PUT /books/{book_id}/invite` | `enabled`、`url`（关闭时为 `null`） |
| `InviteCover` | `GET /invites/{token}` | `title`、`start_date`、`end_date`、`invited_by`（邀请人在书里的名字）、`members`（已经在书里的同行人，每个只带 `name`、`color`）、`unclaimed`（还没人认领的名字，每个只带 `id`、`name`、`color`）、`my_book_id`（来的人已经登录并且已经是这本书的同行人时，是这本书的标识，否则为 `null`） |
| `AcceptInviteResult` | `POST /invites/{token}/accept` 的返回 | `book_id`、`member_id` |
| `BalanceSummary` | `GET /books/{book_id}/balances` | `balances`（`Balance` 的数组，每个同行人一项）、`my_net`（我的应收或应付，`Money`）、`my_spent`（我这趟一共花了多少，含个人花费）、`pending_refunds`（全书还在路上的退税）、`suggested_payer_member_id`（下一笔建议谁付，目前垫得最少的人，可空）、`settled`（是不是已结清） |
| `Settlement` | `GET /books/{book_id}/settlement` | `transfers`（`Transfer` 的数组：算出来的建议在前，已经标记的在后）、`settled` |
| `RateTable` | `GET /books/{book_id}/rates` | `settle_currency`、`rates`（`Rate` 的数组）、`missing`（账里用到了但还没约定汇率的币种） |
| `Budget` | `GET /books/{book_id}/budget` | `total`、`by_day`（每项带 `date`）、`by_category`（带 `category`）、`by_member`（带 `member_id`）。每一项都有 `estimate`（`MoneyRange`，可空）和 `actual`（`Money`），都是结算货币。要看某个数字由哪几笔组成，用同样的条件去查账的列表 |
| `TaxRefundOverview` | `GET /books/{book_id}/tax-refunds` | `totals`：`pending_customs`、`customs_confirmed`、`refunded` 三个 `Money`；`groups`：按护照分组，每组有 `passport_member_id`、`expenses`（`Expense` 的数组）、`estimated`、`refunded`；这一页的金额用购物时的币种，不换算成结算货币；`departure_date`（回程那天）；`rules`（用的是哪份规则资料，例如 `jp`） |
| `TrashEntry` | `GET /books/{book_id}/trash` 的每一项 | 别人的个人花费、别人看不到的附件不在我的回收站里，用 `id` 恢复也是 404。`entity`（`item` `leg` `booking` `expense` `page` `attachment`）、`id`（这一次删除的标识，恢复时用它）、`entity_id`（那条内容的标识）、`title`（那条内容自己的标题，可空）、`deleted_at`、`expires_at`、`deleted_by_member_id` |
| `RevertResult` | 撤回的返回 | `change_set`（撤回产生的新改动组）、`results`：每条操作的 `op_id`、`outcome`（`reverted` 或 `skipped`）、`reason`（跳过时为 `changed_since`）。一条都没撤成时 `change_set` 为 `null`，返回也不带 `X-Change-Set` 头 |
| `HeldResult` | AI 的写入被转为等确认时的 202 返回 | `change_set_id`、`status: "held"` |
| `InboxList` | `GET /books/{book_id}/inbox` | `{"items": [Attachment], "next_cursor": null}`，只有我自己的、还没归档的（`role` 为 `inbox`），按 `created_at` 新的在前。`BookOverview.counts.inbox` 是它的条数 |
| `AttachmentUpload` | `POST /books/{book_id}/attachments` 的 `multipart/form-data` 字段 | `file`（必填，文件本身，文件名取自它）；`target_type`（可选，`expense` `booking` `item`）和 `target_id`（有 `target_type` 时必填）；`taken_at`（可选，RFC 3339，客户端知道的拍摄时间）。不带 `target_type` 进待整理，`role` 为 `inbox`；带了直接挂上去，账上是 `receipt`，其余是 `voucher` |
| `FileAttachment` | `POST …/attachments/{attachment_id}/file` 的请求体 | `{"target": {"type": "expense" \| "booking" \| "item", "id": "…"}}`。返回归档后的 `Attachment` |
| `PhotoUpload` | `POST /books/{book_id}/photos` 的 `multipart/form-data` 字段 | `file`（必填，只能是图片）；`target_type`（`item` `day` `book`）、`target_id`（`day` 为日期，`book` 为书的标识）；`origin`；`source_name`；`source_url`（`origin` 为 `external` 时必填）；`author`、`license`（可选）。一条内容一张主配图：再传一张就是换掉 |
| `DayJournal` | `GET`、`PUT /books/{book_id}/journal/{date}` | `date`、`entries`（`Journal` 的数组，每个写过的同行人一项，按加入顺序） |
| `ShareSettings` | `GET`、`PUT /books/{book_id}/share` | `enabled`；`token`（关闭时为 `null`）；`url`（完整的公开地址 `https://<站点>/s/<token>`，关闭时为 `null`）；`expires_on`（日期，可空）；`mode`（`live` `final`）；`include`（`stay_names` `external_photos` `journals` `ledger` `tax_refunds`，布尔）；`version`（从没保存过为 0）；`updated_at`、`updated_by_member_id`（从没保存过为 `null`）。关掉后 `token` 作废；再打开发一个新的 `token`，不会恢复旧的 |
| `PublicBook` | `GET /public/books/{token}` | **白名单，只有下面列出的字段**：`title`、`start_date`、`end_date`、`timezone`、`local_currency`、`settle_currency`、`mode`、`final_set_at`（`mode` 为 `final` 时定稿的时间，否则 `null`）、`members`（`PublicMember` 的数组，只有 `status` 为 `active` 的，按加入顺序）、`cover_photo`（`PublicPhoto`，可空）、`days`（`PublicDay` 的数组，每天一项）、`pages`（`PublicPage` 的数组，只有 `kind` 为 `page` 的，按 `sort`）、`spending`（`PublicSpending`，`include.ledger` 关时为 `null`）、`tax_refunds`（`PublicTaxRefunds`，`include.tax_refunds` 关时为 `null`） |
| `PublicMember` | `PublicBook.members` | `id`、`name`、`color`。没有 `avatar_url`、`claimed`、账号 |
| `PublicPhoto` | 只读链接里的配图 | `url`（`/api/v1/public/books/{token}/photos/{photo_id}`，跟着 token 走）、`source_name`、`source_url`（可空）、`origin`。`origin` 为 `external` 的只在 `include.external_photos` 打开时出现，否则为 `null`；名字不公开的住宿（`PublicItem.withheld`）的配图也为 `null`；只有 `role` 为 `photo` 的附件能出现，凭证、小票、待整理永远不出现 |
| `PublicDay` | `PublicBook.days` | `date`、`city`、`title`、`stay_title`（`include.stay_names` 关时为 `null`）、`stay_withheld`（当晚有住处但名字不公开时为 `true`）、`photo`（`PublicPhoto`，可空）、`items`（`PublicItem` 的数组，按 `sort`）、`legs`（`PublicLeg` 的数组）、`journals`（`PublicJournal` 的数组，`include.journals` 关时为空数组） |
| `PublicItem` | `PublicDay.items` | `id`、`time`、`type`、`title`、`note`、`place`（`name`、`address`、`maps_url`）、`links`、`highlight`、`transport`（只有 `from`、`to`、`service`、`number`、`depart_time`、`arrive_time`）、`stay`（只有 `check_in_date`、`check_out_date`）、`withheld`、`photo`。`type` 为 `stay` 且 `include.stay_names` 关时：`withheld` 为 `true`，`title`、`note`、`place` 为 `null`，`links` 为空。没有估价、参与人、`booking_id`、`attachment_ids`、确认号、预约号、座位、取票方式、票价 |
| `PublicLeg` | `PublicDay.legs` | `from_item_id`、`to_item_id`、`mode`、`minutes`、`note`。没有 `cost` 和 `maps_url`（两端是住处时地图链接会暴露地址） |
| `PublicJournal` | `PublicDay.journals` | `member_id`、`body_md` |
| `PublicPage` | `PublicBook.pages` | `id`、`title`、`body_md`、`pinned_date` |
| `PublicSpending` | `PublicBook.spending` | `total`、`per_person`（`total` 除以 `members` 人数，向下取整）、`by_category`（`category`、`actual`），都是结算货币的 `Money`。只算共同的花费，个人花费不计入；不含任何一笔账 |
| `PublicTaxRefunds` | `PublicBook.tax_refunds` | `pending_customs`、`customs_confirmed`、`refunded`，当地货币的 `Money`，只算非个人花费的退税 |
| `SnapshotList` | `GET /books/{book_id}/snapshots`（里程碑 3） | 列表格式，`Snapshot` 的数组，新的在前，带 `diff_to_now`、`final_set_at`、`final_set_by_member_id` |
| `RestoreResult` | `POST /books/{book_id}/compare/restore`、`POST /books/{book_id}/snapshots/{snapshot_id}/restore` 的返回（里程碑 3） | `change_set`（恢复产生的新改动组，可以用撤回整组撤销；一处都没恢复时为 `null`，也不带 `X-Change-Set` 头）；`results`：每一处的 `entry_id`、`entity`、`title`（同对比里的）、`outcome`（`restored` 或 `skipped`）、`reason`（跳过时：`changed_since` 传来的版本和现在不同，`settled` 账本已结清、不动账，`unchanged` 现在已经和那一版一样或者标识不认识；恢复了为 `null`）；`pre_snapshot_id`（整版恢复之前自动存的那一版；单处和单组为 `null`） |
| `ConfirmResult` | `POST /books/{book_id}/changes/{change_set_id}/confirm` 的返回（里程碑 3，替代原来直接返回 `ChangeSet`） | `change_set`（确认之后的这一组，`ops` 只含真正生效的）；`results`：等确认时每一条操作的 `op_id`、`outcome`（`applied` 或 `skipped`）、`reason`（跳过时为 `changed_since`：这条内容在 AI 读到之后被别人改过）。一条都没生效时这一组变成 `discarded`，不带 `X-Change-Set` 头 |

`PublicBook` 永远不带：账目明细、余额、转账、汇率、预订项（负责人、确认号、实付）、附件和它们的标识、待整理、改动组、快照、版本号、谁改的、头像和账号、邀请和只读链接的 token、贴进来的原文页。新加的字段默认不出去，要出去必须加进上面的白名单。
