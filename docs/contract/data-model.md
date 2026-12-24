# 数据模型

> **状态** v0.5（2026-12-22）。`openapi.yaml`（0.14.0）是字段和结构的唯一权威。本文只给人看，说明各个实体是什么、字段什么意思；和 `openapi.yaml` 有出入时以 `openapi.yaml` 为准，并改本文。结构名和 `openapi.yaml` 的 `components.schemas` 一致。
> v0.3 按 `openapi.yaml` 改正了：转账的存储字段、附件与配图的上传结构（`UploadAttachmentInput`、`FileAttachmentInput`、`AddPhotoInput`）、快照、对比（`Compare`）和恢复（`RestoreResult`）的结构、确认等确认改动的返回（`ChangeSet` 加 `skipped`）、手记不公开、提醒的 `inbox_pending`。
> v0.4 跟上 0.7.0：名字规则（`NameInput`）、缺汇率的到账退税和 `effective`、结清的条件、转账的权限、配图来源字段、对比的 `change_sets`（`CompareChangeSet`）、提醒的 `count`、只读的 AI 连接不能开书。字符串长度一律按 Unicode 码点算。
> 字段名用 `snake_case`。标 `计算` 的字段由服务端算出，只读。

## 通用约定

| 约定 | 内容 |
|---|---|
| 标识 | 字符串，UUID v7 |
| 公共字段 | 每个可改的旅书实体都有 `id`、`book_id`、`version`（整数，从 1 起，每次修改加一）、`created_at`、`updated_at`、`updated_by_member_id`（最后是谁改的，冲突时用来告诉用户） |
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
| `display_name` | 字符串 | 来自 Nanako。Nanako 没给名字或名字是空白时沿用已经存的名字，新账号叫"同行人" |
| `avatar_url` | 字符串，可空 | |

## 旅书 `Book`

| 字段 | 类型 | 说明 |
|---|---|---|
| `title` | 字符串，1–80 个码点 | |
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
| `deleted_at` | 可空 | 只在"我的旅书"（`BookListEntry`）里有：已删除、还在 7 天恢复期内的书为删除时刻，其余为 `null`。其他接口返回的 `Book` 不带它，删除接口的返回也不带 |

## 同行人 `Member`

| 字段 | 类型 | 说明 |
|---|---|---|
| `name` | 字符串，1–20 个码点 | 在这本书里显示的名字。写入时按 `NameInput`：去掉首尾空格后 1–20 个码点；可以有表情（含变体选择符 U+FE0F、零宽连接符 U+200D）；不能有换行、制表、控制字符、零宽空格 U+200B、行或段落分隔符（U+2028、U+2029）和双向控制符，放在首尾也不行。开书时的 `member_names` 和开发登录的名字也按这条 |
| `claimed` | 布尔 | 有没有连着账号 |
| `status` | `active` `left` `removed` | |
| `color` | 整数 | 头像底色的序号，服务端按加入顺序分配 |
| `avatar_url` | 字符串，可空 | 来自账号 |
| `order` | 整数 | 加入的先后，分摊余数时用 |
| `pending_removal` | 可空 | 有人发起了移除这位同行人、还在等另一个人同意时：`requested_by_member_id`、`requested_at` |

书的概览（`BookOverview.members`）只有 `status` 为 `active` 的同行人；要看已经退出或被移除的人（例如给旧账里的名字），用 `GET /books/{book_id}/members`。

未认领的名字（`claimed` 为 `false`）任何在书的同行人都能直接移除（`status` 变成 `removed`，改动组可以撤回）；移除已认领的人要另一位同行人同意。最后一个已认领的人退出时，同一个改动组里删除这本书（`deleted_at`），7 天内只有这个人能恢复，恢复时也回到书里。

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
| `attachment_ids` | 计算 | 挂在这条上的凭证，没有时为空数组。挂着的附件没有列表接口，逐个按标识取 |

`transport` 只能出现在 `type` 为 `transport` 的日程项上，`stay` 只能出现在 `type` 为 `stay` 的上。改类型时要在同一个补丁里把对不上的那个写成 `null`，否则返回 422 `item_type_details_mismatch`。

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
| `attachment_ids` | 计算 | 挂在这个预订上的凭证，按上传先后。没有凭证时**省略这个字段** |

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
| `effective` | 计算，`Money`，可空 | 换算并减去已到账退税之后的实际花费，结算货币。原币和到账退税各自换算。有结算货币的实际扣款、而到账退税的币种还没有约定汇率时，先取实际扣款，缺的币种列进 `RateTable.missing`，有了汇率再减退税；这样没计入的到账退税也让 `settled` 为 `false`。用到的币种还没有约定汇率、又没填实际扣款时为 `null`，这笔账不计入余额 |
| `attachment_ids` | 计算 | 小票 |

`split.mode` 为 `personal` 时，这笔账只有付款人自己能看到。`split.parts` 里可以有已经退出的人：编辑时 `split` 没改就不用带，原来的分摊保持不变。

**退税 `tax_refund`**

| 字段 | 说明 |
|---|---|
| `status` | `pending_customs`（待出境确认）、`customs_confirmed`（等退款）、`refunded`（已到账）、`failed`（没退成） |
| `passport_member_id` | 用谁的护照 |
| `store` `purchase_date` | 店名和购买日 |
| `tax_rate` | 十进制字符串，`"0.10"` 或 `"0.08"` |
| `tax_included` | `Money`，含税金额。写入时与账款同币种且不得超过账款金额，否则超额返回 422 `rule_violation`（`tax_included_exceeds_amount`） |
| `estimated_refund` | `Money` |
| `refunded` | `Money`，可空，实际到账。不能超过 `tax_included`，超出时返回 422 `rule_violation`（`tax_refund_exceeds_included`） |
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
| `pending_refunds` | `Money`，此人付款的共同账在途退税，只用共同购买判门槛 |

`BalanceSummary.settled` 和 `Settlement.settled` 为 `true` 要同时满足：有共同的账、每笔共同账的 `effective` 都不为 `null`、没有因为缺汇率而没计入的到账退税、每个人的净额为零、没有在途（`sent`）的转账。个人花费不影响。

### 退税汇总 `RefundSummary`

`BalanceSummary` 和 `TaxRefundOverview` 均返回 `refund_summary`。`shared` 只计算共同购买，判门槛时只看共同账。`mine` 计算我付款的共同份额及我的个人购买，判门槛时看我可见的购买。按同护照、同店、同购买日合计非失败记录的去税金额，每笔先向下取整。多人付款时先按汇率换算整笔预计退税，再按付款比例分配到最小货币单位。个人购买不会改变其他同行人的任何结果。

| 字段 | 两个口径均提供 |
|---|---|
| `in_transit` | 结算币预计退税。只计已达门槛的 `pending_customs` 和全部 `customs_confirmed` |
| `below_threshold` | 未达门槛的 `pending_customs` 预计退税，单列，不进在途 |
| `missing_rate_count` | 上述两类因缺少汇率未计入的消费笔数，每个口径每笔只计一次 |
| `unknown_threshold_count` | 没有适用门槛规则的 `pending_customs` 笔数，单列，不进金额或缺汇率笔数 |

原 `BalanceSummary.pending_refunds` 是本人可见的全部在途退税，按本人可见范围判门槛。`Balance.pending_refunds` 是共同口径按付款人分到的份额。二者均排除没有达标的购买。实际到账仍按实际金额影响花费，预计金额不改变净额。

## 转账 `Transfer`

同一本书中同方向、同金额的 `sent` 只能标一次。重复标记返回 `transfer_already_sent`，`details.current` 为现有的 `StoredTransfer`。确认或撤销后可以再标。

建议的转账是算出来的，不存。付款人标记已转或收款人本人直接记录收款时才生成记录。

| 字段 | 说明 |
|---|---|
| `from_member_id` `to_member_id` | |
| `amount` | `Money`，结算货币 |
| `status` | `suggested`（未存）、`sent`、`confirmed` |
| `id` | `suggested` 时为 `null` |
| `version` | `suggested` 时为 `null`。存下来的转账（`StoredTransfer`）有公共字段（`id`、`book_id`、`version`、`created_at`、`updated_at`、`updated_by_member_id`），按转账 ID 确认和撤销时用 `If-Match` 传入 `version`。`updated_by_member_id` 是最后一次标记、确认或重做的人。判断一步确认的撤销权限时，服务端核对创建记录的账号 |

`recordTransferReceived` 仅限收款人本人在网页或 App 操作，必须带幂等键，不传 `If-Match`。同方向已有 `sent` 时只确认同金额的原记录，只有其他金额时返回 422 `transfer_already_sent`，`details.current` 提供同方向标识最小的在途记录供核对。没有在途时，按当前净欠额及净应收额中较小者封顶，直接建 `confirmed`。只有该笔的原记录账号能撤销一步确认，仍按历史中首个创建操作判断，重做也检查权限和余额。

谁能做什么：付款人标"已转"，付款人还没登录、已经退出或被移除时在书的人都能代标；收款人还没登录、已经退出或被移除时，网页上一标就是 `confirmed`（一步结清，只有标记的人能撤）。`sent` 由收款人确认，收款人不在书里或不再被认领时在书的人都能代为确认；`sent` 由付款人或标记的人撤销，付款人离开后在书的人都能撤。主动退出的付款人还能撤销自己标的、还在途的那笔，其余一律 404。分两步确认的转账不能撤。

## 附件 `Attachment`

| 字段 | 类型 | 说明 |
|---|---|---|
| `role` | `inbox` `voucher` `receipt` `photo` | 待整理、凭证、小票、配图 |
| `mime` | `image/jpeg` `image/png` `application/pdf` | 处理后的类型 |
| `size` `filename` | | 处理后的字节数；文件名 |
| `taken_at` | 时间戳，可空 | 拍的时间。服务端优先读图片自带的拍摄时间，没有时用上传时的 `taken_at` 字段 |
| `uploaded_by_member_id` | 标识 | |
| `visibility` | 计算：`book` `private` | 待整理和个人花费的小票是 `private`。按现在挂在哪里算：一笔账改成个人花费，它的小票随之变成 `private` |
| `target` | 对象，可空 | 凭证和小票用 `AttachmentTarget`（`{type, id}`），`type` 为 `expense`、`booking` 或 `item`。配图用 `PhotoTarget`（`{type, id}`）。`book` 的 `id` 取路径中的 `book_id`，`item` 用本书的日程项标识，`day` 用旅书当地日期 `YYYY-MM-DD`，`candidate` 用本书日程项内的候选标识。待整理为 `null` |
| `photo` | 对象，仅配图 | `PhotoSource` 只含 `source_name`（1–200 个码点）、`source_url`（HTTPS 原址，仅 `own` 可为 `null`）和 `origin`（`external`、`own`、`ai_generated`）。外部和 AI 生成的配图只在书内显示，不进入只读链接或导出。上传用 `PhotoSourceInput`（见组合结构）。一个目标最多 6 张配图，默认显示最早的一张 |
| `urls` | 计算 | `content`、`thumb`：`/api/v1/books/{book_id}/attachments/{id}/content` 和 `/thumb`，读取都过权限检查 |

谁能看到：待整理里的只有上传的人；挂在个人花费上的只有那笔账的主人（那笔账进了回收站也一样）；其余同行人都能看到。看不到的，对这个人来说不存在（404，列表、动态、回收站、对比、导出、只读链接里都没有）。

## 页面 `Page` 与手记 `Journal`

| 实体 | 字段 |
|---|---|
| `Page` | `title`、`body_md`、`sort`、`kind`（`page` 或 `original`，后者是贴进来的原文）、`pinned_date`（可空，挂到某一天）、`updated_by_member_id` |
| `Journal` | `member_id`、`date`、`body_md`。只有本人能写 |

里程碑 5 补充：

- 两者都有公共字段（`id`、`version`、`updated_by_member_id` 等），改和删要带 `If-Match`。
- `Page.title` 1–80 字；`Page.body_md`、`Journal.body_md` 最多 65536 字（openapi `maxLength`）。字数按 Unicode 码点算。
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
| `skipped` | 只在确认（`confirm`）的返回里、有跳过时出现：`op_id`、`outcome: "skipped"`、`reason`（`changed_since`：AI 读到之后被别人改过；`settled`：涉及已结清的账，`anchor_missing`：移动锚点已不在目标日）。全部跳过时这一组变成 `discarded` |
| `ops` | 数组：`id`、`entity`（单数：`book` `member` `day` `item` `leg` `booking` `expense` `transfer` `rate` `page` `attachment` `journal` `snapshot`）、`entity_id`（`day` 没有标识，为 `null`）、`date`（`day` 和 `journal` 有，是哪一天；手记没有标题，网页用日期称呼它，例如"改了 12/29 的手记"；其余没有这个字段）、`action`（`create` `update` `delete` `move`）、`title`（那条内容自己的标题，用户写的原文；没有标题的内容，例如路段，为 `null`）、`fields`（`{name, before, after}`）、`reverted` |

## 快照 `Snapshot`

| 字段 | 说明 |
|---|---|
| `id` `book_id` `created_at` | 快照不可修改，没有 `version` |
| `kind` | `auto_ai` `auto_daily` `auto_restore` `auto_import` `manual` `final`。设为定稿时复制那一版、新建一版 `final`，原来那版保留 |
| `name` | `manual` 和 `final` 有名字（1–80 个码点，openapi `Title`；网页限 40 字）；自动存的为 `null`，由前端按 `kind`、时间和人拼出名字。网页"存一版"可以传 `final: true` 直接存成当前定稿（`kind` 为 `final`），一个改动组完成，撤回它恢复上一版定稿 |
| `created_by_member_id` | 可空。`auto_ai`：是谁的 AI 改的；`auto_restore`：谁点的整版恢复；`manual` `final`：谁存的；`auto_daily` `auto_import`：`null`，旧数据同样处理。仅因个人改动生成的自动快照只对本人可见，所有快照按当前访问者权限过滤个人内容 |
| `change_set_id` | 可空。`auto_ai` 时紧接着的那个改动组；`auto_restore` 时那次整版恢复的改动组 |
| `is_current_final` | 计算。是不是当前的定稿，一本书同一时间只有一个；为 `true` 时 `kind` 一定是 `final`。`kind` 为 `final` 而这里为 `false` 的，是以前的定稿 |
| `diff_to_now` | 计算。和现在相比有几处不同，等于这一版和现在对比的 `summary.total` |
| 内容 | 不在接口里返回。整本书的行程、路段、每一天自己的字段（城市、标题、配图）、预订、账、页面，附件只记引用（技术方案 §4.5）。手记、汇率、转账不在快照里 |

## 对比结果 `Compare`（计算）

`GET /books/{book_id}/compare` 的返回，按 `from` 到 `to` 的方向比。两端都按当前身份的权限过滤：别人的个人花费、别人看不到的附件不出现，也不计入任何数字。

| 字段 | 说明 |
|---|---|
| `from` | 快照标识 |
| `to` | 快照标识，或 `now` |
| `summary` | `total`（全部差别的条数）、`via_ai`（其中经 AI 的条数）、`by_category`（`items` `legs` `bookings` `ledger` `attachments` `pages` 各有几条）、`by_kind`（`add` `remove` `modify` 各有几条）、`budget`（两端的预算和实际：`before`、`after`） |
| `sections` | 数组，先按日期从早到晚，再是 `bookings` `ledger` `pages`。没有差别时为空数组。每节：`key`（日期，或 `bookings` `ledger` `pages`）、`label`、`entries`（`CompareEntry` 的数组，至少一条） |
| `change_sets` | 数组，必有。返回的条目引用到、当前身份看得到的改动组，按条目第一次引用的顺序去重，`via_ai_only` 筛过之后不再补别的组；没有时为 `[]`。每项是 `CompareChangeSet` |

**一个改动组 `CompareChangeSet`**

| 字段 | 说明 |
|---|---|
| `id` | 改动组标识，恢复一组时传它（`change_set_id`） |
| `actor` | 同 `ChangeSet.actor` |
| `via_ai` | `actor.via` 为 `mcp` 时为 `true` |
| `summary` | AI 写的说明；网页的操作、没写说明、或组里有我看不到的操作时为 `null` |
| `created_at` | 建组的时间 |

前端按 `entries[].change_set_id` 找到对应的组，显示是谁、什么时候、为什么改的；恢复一组时传 `change_set_id`。

**一处差别 `CompareEntry`**

| 字段 | 说明 |
|---|---|
| `entity` | `item` `leg` `booking` `expense` `transfer` `rate` `page` `journal` `attachment`，或 `day`（这一天自己的城市、标题、配图） |
| `entity_id` | 标识；`day` 为 `null` |
| `date` | 只有 `day` 有 |
| `kind` | `add` `remove` `modify`。挪动表现为 `date` 或 `sort` 变了的 `modify` |
| `title` | 那条内容自己的标题，用户写的原文；没有标题的为 `null` |
| `fields` | `{name, before, after}`。新增和删除列出整条的可见字段，修改只列变了的 |
| `count` | 这一处合并了几次改动 |
| `change_set_id` `actor` | 最后一个动过这条内容的改动组和它的行动者；不知道时都为 `null`（例如定稿可能复制了更早的内容，服务端不猜）。回收站清理之后，删除仍按目标快照当时的操作追溯 |
| `version` | 查询时这条内容**现在**的版本，现在不存在为 0。单处恢复时作为 `If-Match` 传回 |
| `paragraphs` | 只有 `page` `journal` 可能有：段落的增删（`kind`、`index`、`text`） |
| `balance_effects` | 只有 `expense` `transfer` `rate` 可能有：每个人的净额变了多少（`member_id`、`delta`） |

前端用 `entity:entity_id`（`day` 用 `day:<日期>`）作这一处的标识。

## AI 连接 `AIConnection`

只属于授权它的那个人，别人看不到，也改不了。

| 字段 | 说明 |
|---|---|
| `id` | |
| `version` | 里程碑 3 新增。整数，每次修改加一。改和断开时带 `If-Match` |
| `client_name` | 客户端的名字，客户端自己报的，原样返回 |
| `created_at` | 里程碑 3 新增。什么时候连上的（同意授权的时间） |
| `book_ids` | 只能选本人在的书。退出、被移除或解除认领时，从本人所有连接中移去这本书，范围有变化的连接 `version` 加一。重新加入后须本人重新勾选。仅删除再恢复旅书且同行人身份未变时保留范围 |
| `access` | `read` `write` |
| `can_create_books` | 布尔。只有 `access` 为 `write` 时能为 `true`：只读又能开书的组合会被拒绝（400，字段 `can_create_books`），降为只读时要同时关掉 |
| `hold_changes` | 布尔，改动先等本人确认。默认 `false` |
| `last_used_at` | 时间戳，可空。从没用过为 `null` |

## 只读链接 `ShareLink`

接口里的形状是下面组合结构里的 `ShareSettings`。

| 字段 | 说明 |
|---|---|
| `enabled` `token` | 关闭时 `token` 为 `null` |
| `expires_at` `expires_on` | 失效的时刻，和按书的时区算的最后可见日期，都可空；都为 `null` 表示不限期 |
| `mode` | `live`（跟着现在走）、`final`（停在定稿） |
| `include` | `ShareInclude` 中的 `stay_names`、`ledger`、`tax_refunds` 都默认 `false`。手记不公开，`journals` 固定为 `false`，写 `true` 返回 400。外部和 AI 生成的配图不公开，旧的分享开关无效 |

## 提醒 `Attention`（计算）

| 字段 | 说明 |
|---|---|
| `kind` | `booking_due`、`decision_due`、`free_cancel_due`、`sale_opens`、`transfer_to_confirm`、`transfer_received`（收款人本人确认后 7 天内通知付款人）、`expense_changed`、`held_change_set`、`approval_needed`（有一个删除旅书或移除同行人的请求等我同意）、`restored`、`final_set`、`inbox_pending`（我在一本未归档的书里有文件在待整理：每本书一条，带 `count`，`target.type` 为 `attachment`、指向最新的一件，`subject`、`date`、`actor_member_id` 为 `null`；没有待整理时没有这一条） |
| `overdue` | `booking_due` 的截止日早于旅书当地今天时为 `true`，否则为 `false` |
| `assignee_member_id` | 预订、开售、免费取消或待确认转账转给全员时提供，保留原负责人或收款人，未指派时为 `null` |
| `count` | 只有 `inbox_pending` 有：这本书里我待整理的文件数，至少 1 |
| `target` | `{book_id, type, id}`。`type`：`booking` `item` `transfer` `expense` `change_set` `snapshot` `book` `member` `attachment`。`approval_needed` 的目标是要删除的书（`book`，`subject` 是书名）或要移除的同行人（`member`，`subject` 是这个人在书里的名字），`actor_member_id` 是发起的人。跳到哪个页面由前端决定 |
| `subject` | 相关那条内容的标题，用户写的原文，可空 |
| `date` | 相关的日期，例如最晚哪天订，可空 |
| `actor_member_id` | 是谁引起的，可空 |

提醒不带现成的句子，句子由前端按 `kind` 拼。归档停止全部提醒，旅行结束次日停止行程类提醒。只列我还在的书；`GET /me/attention?book_id=…` 只看一本。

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
| `BalanceSummary` | `GET /books/{book_id}/balances` | `balances`（`Balance` 的数组，每个同行人一项）、`my_net`（我的应收或应付，`Money`）、`my_spent`（我这趟一共花了多少，含个人花费）、`pending_refunds`（本人可见的在途退税）、`refund_summary`（共同和我的两种口径）、`suggested_payer_member_id`（下一笔建议谁付，目前垫得最少的人，可空）、`settled`（是不是已结清） |
| `Settlement` | `GET /books/{book_id}/settlement` | `transfers`（`Transfer` 的数组：算出来的建议在前，已经标记的在后）、`settled` |
| `RateTable` | `GET /books/{book_id}/rates` | `settle_currency`、`rates`（`Rate` 的数组）、`missing`（账里用到了但还没约定汇率的币种） |
| `Budget` | `GET /books/{book_id}/budget` | `total`、`by_day`（每项带 `date`）、`by_category`（带 `category`）、`by_member`（带 `member_id`）。每一项都有 `estimate`（`MoneyRange`，可空）和 `actual`（`Money`），都是结算货币。要看某个数字由哪几笔组成，用同样的条件去查账的列表 |
| `TaxRefundOverview` | `GET /books/{book_id}/tax-refunds` | `totals`：`pending_customs`、`customs_confirmed`、`refunded` 三个 `Money`；`groups`：按护照分组，每组有 `passport_member_id`、`expenses`（`Expense` 的数组）、`estimated`、`refunded`；原 `totals` 和分组金额仅按旅书当地币和登记状态统计，含未达门槛的购买。`refund_summary` 按结算币统计；`departure_date`（回程那天）；`rules`（用的是哪份规则资料，例如 `jp`） |
| `TrashEntry` | `GET /books/{book_id}/trash` 的每一项 | 别人的个人花费、别人看不到的附件不在我的回收站里，用 `id` 恢复也是 404。`entity`（`item` `leg` `booking` `expense` `page` `attachment`）、`id`（这一次删除的标识，恢复时用它）、`entity_id`（那条内容的标识）、`title`（那条内容自己的标题，可空）、`deleted_at`、`expires_at`、`deleted_by_member_id` |
| `RevertResult` | 撤回的返回 | `change_set`（撤回产生的新改动组）、`results`：每条操作的 `op_id`、`outcome`（`reverted` 或 `skipped`）、`reason`（跳过时为 `changed_since`）。一条都没撤成时 `change_set` 为 `null`，返回也不带 `X-Change-Set` 头 |
| `HeldResult` | AI 的写入被转为等确认时的 202 返回 | `change_set_id`、`status: "held"` |
| `InboxList` | `GET /books/{book_id}/inbox` | 列表格式，`Attachment` 的数组，分页。只有我自己的、还没归档的（`role` 为 `inbox`），新的在前。`BookOverview.counts.inbox` 是它的总数 |
| `UploadAttachmentInput` | `POST /books/{book_id}/attachments` 的 `multipart/form-data` 字段 | `file`（必填，只一个，文件名取自它）；`target`（可选，一个 `application/json` 部分，`{"type": "expense" \| "booking" \| "item", "id": "…"}`）；`taken_at`（可选，RFC 3339）。不带 `target` 进待整理，`role` 为 `inbox`；带了直接挂上去，账上是 `receipt`，其余是 `voucher`。没有别的字段 |
| `FileAttachmentInput` | `POST …/attachments/{attachment_id}/file` 的请求体 | `{"target": {"type": "expense" \| "booking" \| "item", "id": "…"}}`。返回归档后的 `Attachment` |
| `AddPhotoInput` | `POST /books/{book_id}/photos` 的 `multipart/form-data` 字段 | 必填 `file`（只能是图片）、`target`（JSON，`PhotoTarget`）和 `photo`（JSON，`PhotoSourceInput`），可选 `taken_at`。`target.type` 为 `book`、`item`、`day` 或 `candidate`，`id` 分别为路径中的 `book_id`、本书的日程项标识、旅书当地日期 `YYYY-MM-DD` 或本书日程项内的候选标识。有候选的日程项即使已经选定，也要用 `candidate`，传 `item` 返回 400 `invalid_request`。不带 `If-Match`。一个目标最多 6 张，默认显示最早的一张 |
| `PhotoSourceInput` | `AddPhotoInput.photo` | `origin` 必填。`external` 和 `ai_generated` 还必须提供真实来源名 `source_name` 和 HTTPS 原址 `source_url`。本人拍摄（`own`）须上传图片文件，`source_url` 可省略或传 `null`，提供时只作来源记录。`own` 的 `source_name` 省略或为 `null` 时取上传者当时在书里的名字 |
| `DayJournal` | `GET`、`PUT /books/{book_id}/journal/{date}` | `date`、`entries`（`Journal` 的数组，每个写过的同行人一项，按加入顺序） |
| `ShareSettings` | `GET`、`PUT /books/{book_id}/share` | `enabled`；`token`（关闭时为 `null`）；`url`（完整的公开地址 `https://<站点>/s/<token>`，关闭时为 `null`）；`expires_at`（时刻，可空）、`expires_on`（日期，可空）；`mode`（`live` `final`）；`include`（`ShareInclude`，见「只读链接」）；`version`（从没保存过为 0）；`updated_at`、`updated_by_member_id`（从没保存过为 `null`）。关掉后 `token` 作废；再打开发一个新的 `token`，不会恢复旧的 |
| `PublicBook` | `GET /public/books/{token}` | **白名单，只有下面列出的字段**：`title`、`start_date`、`end_date`、`timezone`、`local_currency`、`settle_currency`、`mode`、`final_set_at`（`mode` 为 `final` 时定稿的时间，否则 `null`）、`members`（`PublicMember` 的数组，只有 `status` 为 `active` 的，按加入顺序）、`cover_photo`（`PublicPhoto`，可空）、`days`（`PublicDay` 的数组，每天一项）、`pages`（`PublicPage` 的数组，只有 `kind` 为 `page` 的，按 `sort`）、`spending`（`PublicSpending`，`include.ledger` 关时为 `null`）、`tax_refunds`（`PublicTaxRefunds`，`include.tax_refunds` 关时为 `null`） |
| `PublicMember` | `PublicBook.members` | `id`、`name`、`color`。没有 `avatar_url`、`claimed`、账号 |
| `PublicPhoto` | 只读链接里的配图 | 只公开本人拍摄且允许分享的配图（`role` 为 `photo`）。返回 `url`（`/api/v1/public/books/{token}/photos/{photo_id}`）、`source_name`、`source_url`（可空）和 `origin`（固定为 `own`）。隐藏住处时（`PublicItem.withheld` 为 `true`），其配图为 `null`。凭证、小票、待整理永远不出现 |
| `PublicDay` | `PublicBook.days` | `date`、`city`、`title`、`stay_title`（`include.stay_names` 关时为 `null`）、`stay_withheld`（当晚有住处但名字不公开时为 `true`）、`photo`（`PublicPhoto`，可空）、`items`（`PublicItem` 的数组，按 `sort`）、`legs`（`PublicLeg` 的数组）、`journals`（手记不公开，始终是空数组） |
| `PublicItem` | `PublicDay.items` | `id`、`time`、`type`、`title`、`note`、`place`（`name`、`address`、`maps_url`）、`links`、`highlight`、`transport`（只有 `from`、`to`、`service`、`number`、`depart_time`、`arrive_time`）、`stay`（只有 `check_in_date`、`check_out_date`）、`withheld`、`photo`。`type` 为 `stay` 且 `include.stay_names` 关时：`withheld` 为 `true`，`title`、`note`、`place` 为 `null`，`links` 为空。没有估价、参与人、`booking_id`、`attachment_ids`、确认号、预约号、座位、取票方式、票价 |
| `PublicLeg` | `PublicDay.legs` | `from_item_id`、`to_item_id`、`mode`、`minutes`、`note`。没有 `cost` 和 `maps_url`（两端是住处时地图链接会暴露地址） |
| `PublicPage` | `PublicBook.pages` | `id`、`title`、`body_md`、`pinned_date` |
| `PublicSpending` | `PublicBook.spending` | `total`、`per_person`（`total` 除以 `members` 人数，向下取整）、`by_category`（`category`、`actual`），都是结算货币的 `Money`。只算共同的花费，个人花费不计入；不含任何一笔账 |
| `PublicTaxRefunds` | `PublicBook.tax_refunds` | `pending_customs`、`customs_confirmed`、`refunded`，当地货币的 `Money`，只算非个人花费的退税 |
| `SnapshotList` | `GET /books/{book_id}/snapshots`（里程碑 3） | 列表格式，`Snapshot` 的数组，新的在前，分页，带 `diff_to_now` 和 `is_current_final` |
| `RestoreResult` | `POST /books/{book_id}/compare/restore`、`POST /books/{book_id}/snapshots/{snapshot_id}/restore` 的返回（里程碑 3） | `change_set_id`（恢复产生的改动组，可以用撤回整组撤销；一处都没恢复时为 `null`，也不带 `X-Change-Set` 头）；`restored`（恢复了几处）；`skipped`：每个跳过的 `entity`、`entity_id`、`date`（只有 `day` 有）、`reason`（`settled` 账已结清、`conflict` 之后被改过、`forbidden` 无权改、`referenced` 被别的内容引用着）。整版恢复之前自动存的那一版不在返回里，在快照列表里找最新的 `auto_restore` |

`PublicBook` 永远不带：账目明细、余额、转账、汇率、预订项（负责人、确认号、实付）、附件和它们的标识、待整理、改动组、快照、版本号、谁改的、头像和账号、邀请和只读链接的 token、贴进来的原文页、手记。新加的字段默认不出去，要出去必须加进上面的白名单。

### 共享图册（里程碑 8）

| 结构 | 用途 | 字段与约束 |
|---|---|---|
| `AlbumPhoto` | 同行人上传的原件 | 公共版本字段加 `uploaded_by_member_id`、原文件名 `filename`、按内容识别的 `mime`、原件字节数 `size`、小写十六进制 `sha256`、可空的像素尺寸 `width`、`height`、拍摄时间与来源、归属、预览和生命周期状态。上传人退出后保留原成员编号 |
| `AlbumRegister` | 登记原件 | 必填 `filename`、`size`、`sha256`，可选 `declared_mime`、`taken_at`、`date`、`item_id` 及成对的 `width`、`height`。登记尺寸各为 1 至 16384 的整数，长短边之比不超过 20。生成预览后按摆正的原件实测尺寸更新，采用客户端 JPEG 时改用其摆正后的实测尺寸。同书同上传账号同摘要唯一 |
| `AlbumSummary` | 概况 | `total`、`unsorted`、`by_date`、`by_item`、`by_member` 只统计已完成且未删除的照片。分组由对应标识和 `count` 组成。`used_bytes` 含未完成登记和可恢复的原件，另有 `quota_bytes` 和 `max_file_bytes`，按十进制 GB、MB 换算 |
| `AlbumPhotoList` | 照片分页 | `items` 为照片数组，`next_cursor` 为空时结束 |
| `AlbumDestination` | 单张或批量归属 | 至少给 `date`、`item_id` 之一。指定景点时取该项当前日期。只给日期会清空景点，只清空景点保留日期。日期置空且无景点表示未归类 |
| `AlbumMove` | 批量整理 | `photos` 为不重复的照片编号和版本对，`destination` 为归属 |
| `AlbumBatch` | 批量删除或恢复 | `photos` 为 1 至 200 个照片编号和版本对，仅上传者，整批原子提交 |
| `AlbumMoved` | 批量结果 | `items` 为按输入顺序返回的照片 |
| `AlbumSelection` | 勾选下载 | `ids` 为1 至 10000 个不重复的照片编号 |
| `AlbumTicket` | 勾选下载凭据 | `selection` 为 32 字节随机值的无填充 base64url 编码，单次使用，按书、账号和当前会话校验。`expires_at` 为五分钟后的到期时间 |
| `AlbumCoverResult` | 配图结果 | 只返回配图的 `id`、`version`、`origin` 和 `source_name` |
| `AlbumCover` | 设为配图 | `target` 只接受某一天或日程项。以大图预览制作独立配图，来源只保存 `origin`（`own`）和 `source_name`（上传人在书里的名字）。读取这张配图时，`PhotoSource` 和 `PublicPhoto` 中的 `source_url` 均为 `null` |
| `AlbumActivity` | 上传动态 | `id`、`member_id`、完成时的 `date`、`item_id`、`count`、`last_uploaded_at`，不携带文件内容、地址或摘要 |
| `AlbumActivityList` | 上传动态分页 | `items` 为上传动态，`next_cursor` 为空时结束 |

`taken_at` 优先采用原件拍摄时间，缺时区按旅书时区解释。其次采用客户端时间，均无则为 `null`。`taken_at_source` 依次为 `embedded`、`client`、`none`。未指定归属时换算为旅书当地日期，超出旅程或无时间为未归类。景点移动不改照片日期，删除景点只清空照片的 `item_id`。恢复景点不重新挂回照片，旅书改时区不重算已归类日期。

`state` 从 `uploading` 到 `ready`。仅上传账号仍是同行人时能删除或恢复，删除时为 `deleted` 并记录 `deleted_at`，其余状态该字段为空。每人每书未完成的登记最多 50 条，合计最多为 2 GB 和单件上限中的较大值。未完成登记保留 24 小时，上传者可取消并立即释放容量。已完成照片删除后保留 30 天，仍计入容量，期间重复登记返回原删除记录。登记在同一事务中按书加锁并检查容量计数，插入或硬删除时同步增减。后台清除记录和对象。新认领同名成员的其他账号不继承删除权。

`preview` 为 `pending`、`ready` 或 `none`。`needs_client_preview` 在登记时按文件名、声明类型、字节数及可选尺寸估算，格式不支持或超预算时为真，预览失败时也会置为真。所有能在本地解码的照片都应在完成前传 JPEG 预览，服务端优先解码原件。完成后预览尚未就绪仍可由上传者补传 JPEG。长边上限 400 和 2048 的两档 JPEG 不带拍摄信息。位置信息只保留在原件中。未知格式仅在图片或 RAW 扩展名白名单内按 `application/octet-stream` 保存。图册不进入只读分享、改动组、回收站、快照、版本对比、恢复和便携导出（`format=archive`）。转成的独立配图遵循现有配图规则。

## 站点反馈（里程碑 12）

反馈独立于旅书，不写旅书、改动组、动态、回收站、快照或导出。所有者是站点运维身份。身份和接口见 [api.md](api.md#站点反馈和版本里程碑-12)。

- `FeedbackPayload` 只收明列字段，均必传。`text` 为 1–2000 码点的非空白文字，`category` 为 `bug/usability/feature`。`page_type` 用页面分类，弹窗用所在页，未知为 `other`。`module` 是[清单](feedback-modules.json)内同页代码（含退役代码），整页或不定位填 null。`point` 可空，有模块才能传，x、y 均为 0–1000 整数。
- `platform` 与会话一致。`client_version` 在网页为 12 位提交号，`build` 为 null。App 用三段数字和正整数构建号。读不到版本填 `unknown`，未知构建号为 null。`os_version` 只收列举的系统和数字版本或 `unknown`。字号、明暗、联网按枚举和布尔值。`recent_error` 可空，仅由客户端选取最近两分钟出错的本站模板、枚举码和可空的 32 位小写十六进制请求编号。不要传实际地址、书信息或设备标识。
- `tp_feedback` 按 UUID v7 保存账号、表单、状态和版本、状态起点、公开进度时间、已读位置、是否再说过、队列优先级、决定、草稿、重复关联、任务和修复版本。`tp_feedback_events` 按条记录行动者类型、时间、前后状态和事件类型，`tp_feedback_replies` 保存对应句式或文字。时间线按事件顺序，`MyFeedbackDetail` 排除私有事件；`OwnerFeedbackDetail` 另带当前显示名和处理字段。草稿、决定、任务号、已读不触发小圆点或重置状态倒计时。
- `tp_feedback_images` 单独保存处理后的字节和类型。`tp_feedback_keys` 按账号与键的摘要防重，键时刻满 90 天清除，撤回即清除请求摘要和关联。`tp_feedback_rate` 只留 24 小时受理时刻。`tp_feedback_withdrawn` 只留编号和撤回时间 30 天。写操作和系统跟随同事务提交。
- 等回答 14 天、已修复或不改 30 天无回应自动结束。结束 90 天或未结束且最后进展满 180 天即不可读。启动和每小时清理，手动 `cleanup` 同理。撤回、删除、到期均清除原文、截图、回复、草稿和事件，队列仅保留撤回编号。备份只含表结构，恢复后反馈为空。
