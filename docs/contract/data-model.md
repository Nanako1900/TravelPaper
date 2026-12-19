# 数据模型

> **状态**：v0.1（2026-12-19）。这是前后端共享的字段定义。`openapi.yaml` 落地之后，以它为准，本文保留为说明。
> 字段名用 `snake_case`。标 `计算` 的字段由服务端算出，只读。

## 通用约定

| 约定 | 内容 |
|---|---|
| 标识 | 字符串，UUID v7 |
| 公共字段 | 每个可改的实体都有 `id`、`book_id`、`version`（整数，从 1 起，每次修改加一）、`created_at`、`updated_at` |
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
| `baseline` | 计算，可空 | 当前定稿：`snapshot_id`、`set_at`、`set_by_member_id`、`changes_since`、`ai_changes_since` |
| `me` | 计算 | 当前登录的人在这本书里的 `member_id` |

## 同行人 `Member`

| 字段 | 类型 | 说明 |
|---|---|---|
| `name` | 字符串，1–20 字 | 在这本书里显示的名字 |
| `claimed` | 布尔 | 有没有连着账号 |
| `status` | `active` `left` `removed` | |
| `color` | 整数 | 头像底色的序号，服务端按加入顺序分配 |
| `avatar_url` | 字符串，可空 | 来自账号 |
| `order` | 整数 | 加入的先后，分摊余数时用 |

## 某一天 `Day`

日期由书的起止日期决定，不需要创建。

| 字段 | 类型 | 说明 |
|---|---|---|
| `date` | 日期 | |
| `city` | 字符串，可空 | |
| `title` | 字符串，可空 | 例如"京都一日游" |
| `stay_item_id` | 计算，可空 | 当晚的住处 |
| `drift` | 计算 | 这一天和定稿相比有几处不同 |
| `photo_id` | 标识，可空 | 这一天的配图 |

## 日程项 `Item`

| 字段 | 类型 | 说明 |
|---|---|---|
| `date` | 日期 | |
| `sort` | 字符串 | 同一天内的排序键。有时刻的按时刻排，没有的按它排。客户端不解析它，移动用专门的接口 |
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
| `effective` | 计算，`Money` | 换算并减去已到账退税之后的实际花费，结算货币 |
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
| `hint` | 计算。按规则资料给出的提示，例如同店同日还差多少到门槛 |

不退税的账，`tax_refund` 为 `null`。

## 汇率 `Rate`

| 字段 | 说明 |
|---|---|
| `currency` | 外币 |
| `rate` | 十进制字符串。1 单位外币折合多少结算货币 |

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

## 附件 `Attachment`

| 字段 | 类型 | 说明 |
|---|---|---|
| `role` | `inbox` `voucher` `receipt` `photo` | 待整理、凭证、小票、配图 |
| `mime` `size` `filename` | | |
| `taken_at` | 时间戳，可空 | |
| `uploaded_by_member_id` | 标识 | |
| `visibility` | `book` `private` | 待整理和个人花费的小票是 `private` |
| `target` | 对象，可空 | `{type, id}`，`type`：`expense` `booking` `item` `day` `book` |
| `photo` | 对象，仅配图 | `source_name`、`source_url`、`origin`（`external` `own` `ai_generated`） |
| `urls` | 计算 | `content`、`thumb` |

## 页面 `Page` 与手记 `Journal`

| 实体 | 字段 |
|---|---|
| `Page` | `title`、`body_md`、`sort`、`kind`（`page` 或 `original`，后者是贴进来的原文）、`pinned_date`（可空，挂到某一天）、`updated_by_member_id` |
| `Journal` | `member_id`、`date`、`body_md`。只有本人能写 |

## 改动组 `ChangeSet`

| 字段 | 说明 |
|---|---|
| `actor` | `member_id`、`via`（`web` `mcp`）、`ai_connection_id`、`client_name` |
| `summary` | 一句说明。网页的单次保存由服务端生成 |
| `status` | `applied` `held` `reverted` `partially_reverted` `discarded` |
| `op_count` | 操作条数 |
| `pre_snapshot_id` | 这组改动之前自动存的快照，可空 |
| `ops` | 数组：`id`、`entity`、`entity_id`、`action`（`create` `update` `delete` `move`）、`title`、`fields`（`{name, before, after}`）、`reverted` |

## 快照 `Snapshot`

| 字段 | 说明 |
|---|---|
| `kind` | `auto_ai` `auto_daily` `auto_restore` `auto_import` `manual` `final` |
| `name` | 显示的名字 |
| `created_by_member_id` | 可空 |
| `change_set_id` | `auto_ai` 时，对应的改动组 |
| `is_current_final` | 是不是当前的定稿 |
| `diff_to_now` | 计算。和现在相比有几处不同 |

## 对比结果 `Compare`（计算）

| 字段 | 说明 |
|---|---|
| `from` `to` | 快照标识，`to` 为 `now` 表示现在 |
| `summary` | `total`、`via_ai`、`by_category`（行程、路段、预订、账本、附件、页面各几处） |
| `sections` | 数组。`key`（日期，或 `bookings` `ledger` `pages`）、`label`、`entries` |
| `entries[]` | `entity`、`entity_id`、`kind`（`add` `remove` `modify`）、`title`、`fields`、`count`、`change_set_id`、`actor`、`balance_effects`（仅账本） |

## AI 连接 `AIConnection`

| 字段 | 说明 |
|---|---|
| `client_name` | 客户端的名字 |
| `book_ids` | 能碰哪几本书 |
| `access` | `read` `write` |
| `can_create_books` | 布尔 |
| `hold_changes` | 布尔，改动先等本人确认 |
| `last_used_at` | 时间戳，可空 |

## 只读链接 `ShareLink`

| 字段 | 说明 |
|---|---|
| `enabled` `token` `expires_at` | |
| `mode` | `live`（跟着现在走）、`final`（停在定稿） |
| `include` | `ledger`、`tax_refunds`、`stay_names`、`external_photos`，都默认 `false` |

## 提醒 `Attention`（计算）

`kind`：`booking_due`、`free_cancel_due`、`sale_opens`、`transfer_to_confirm`、`expense_changed`、`held_change_set`、`restored`、`final_set`。每条带一句标题和要跳去的位置。
