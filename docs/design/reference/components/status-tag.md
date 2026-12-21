# 状态标签

> ui.md §6：小的圆角标签，按 §3 的颜色规则

## 1. 要处理 attention（待订）

取自 [`reading/bookings--default`](../reading/bookings--default.md)

![要处理 attention（待订）](status-tag--1.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「待订」 | 39.8×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 琥珀 `--color-attention` | 琥珀底 `--color-attention-soft` |  | 标签圆角 `--radius-tag` 6 |  |

## 2. 办完了 done（已订）

取自 [`reading/bookings--default`](../reading/bookings--default.md)

![办完了 done（已订）](status-tag--2.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「已订」 | 39.8×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 绿 `--color-done` | 绿底 `--color-done-soft` |  | 标签圆角 `--radius-tag` 6 |  |

## 3. 修改 accent

取自 [`activity-history-ai/history--default`](../activity-history-ai/history--default.md)

![修改 accent](status-tag--3.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「~ 修改」 | 50.9×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 蓝（深） `--color-accent-strong` | 蓝（浅） `--color-accent-soft` |  | 标签圆角 `--radius-tag` 6 |  |

## 4. 新增 done

取自 [`activity-history-ai/history--default`](../activity-history-ai/history--default.md)

![新增 done](status-tag--4.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「+ 新增」 | 50.9×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 绿 `--color-done` | 绿底 `--color-done-soft` |  | 标签圆角 `--radius-tag` 6 |  |

## 5. 删除 removed

取自 [`activity-history-ai/activity--default`](../activity-history-ai/activity--default.md)

![删除 removed](status-tag--5.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「− 删除」 | 50.9×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 橙（删除）字 `--color-removed` | 橙（删除）底 `--color-removed-soft` |  | 标签圆角 `--radius-tag` 6 |  |

## 6. 中性 neutral（定稿于）

取自 [`reading/today--before`](../reading/today--before.md)

![中性 neutral（定稿于）](status-tag--6.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「定稿于 11/29」 | 86.3×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 墨 2 `--color-ink-2` | 中性底 `--color-muted` |  | 标签圆角 `--radius-tag` 6 |  |

## 7. 待定（时间线里）

取自 [`reading/itinerary--day4-candidates`](../reading/itinerary--day4-candidates.md)

![待定（时间线里）](status-tag--7.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 标签「待定 · 3 个备选 · 12/3前决定」 | 168.3×25 | 根 | 4/8/4/8 | 标签 `--text-label` 12/17 · 600 | 琥珀 `--color-attention` | 琥珀底 `--color-attention-soft` |  | 标签圆角 `--radius-tag` 6 |  |

## 不是令牌的值

没有。
