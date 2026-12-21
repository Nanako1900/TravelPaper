# 输入框

> ui.md §6：44 高，强边线，圆角 10；出错时边线变橙；表单的每个输入框都有标签

## 1. 默认（带标签）

取自 [`foundation/new-book--default`](../foundation/new-book--default.md)

![默认（带标签）](input--1.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 文字「标题」 | 316×19 | 根 |  | 次要文字 `--text-secondary` 13/19 · 500 | 墨 2 `--color-ink-2` |  |  |  |  |
| 2 | 输入框「标题」 | 316×44 | 0, 25 | 0/12/0/12 |  |  |  | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |

## 2. 聚焦

取自 [`foundation/new-book--default`](../foundation/new-book--default.md)；可点区域 316×44

![聚焦](input--2.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 输入框「标题」 | 316×44 | 根 | 0/12/0/12 |  |  | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 | 焦点环 2 蓝 `--color-accent`，外扩 2 |

## 3. 出错（带说明）

取自 [`foundation/new-book--invalid`](../foundation/new-book--invalid.md)

![出错（带说明）](input--3.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 文字「标题」 | 316×19 | 根 |  | 次要文字 `--text-secondary` 13/19 · 500 | 墨 2 `--color-ink-2` |  |  |  |  |
| 2 | 输入框「标题」 | 316×44 | 0, 25 | 0/12/0/12 |  |  |  | 1 橙（应付） `--color-payable` | 控件圆角 `--radius-control` 10 | 焦点环 2 蓝 `--color-accent`，外扩 2 |
| 3 | 提示「写一个标题」 | 316×19 | 0, 75 |  | 次要文字 `--text-secondary` 13/19 · 400 | 橙（应付） `--color-payable` |  |  |  |  |

## 4. 日期

取自 [`foundation/new-book--default`](../foundation/new-book--default.md)；可点区域 152×44

![日期](input--4.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 输入框「出发」 | 152×44 | 根 | 0/12/0/12 |  |  | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |

## 5. 选择框

取自 [`foundation/new-book--more`](../foundation/new-book--more.md)；可点区域 316×44

![选择框](input--5.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 选择框「结算货币 = 日元 JPY」 | 316×44 | 根 | 0/36/0/12 | 16px（无令牌）/21 · 400 | 墨 `--color-ink` | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |

## 不是令牌的值

- 字号：16px（变体 5 #1）
