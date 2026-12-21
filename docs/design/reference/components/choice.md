# 选项（Choice）

> ui.md §6：44 高的单选或多选胶囊

## 1. 记一笔面板里的一组

取自 [`ledger/ledger--add-expense`](../ledger/ledger--add-expense.md)；可点区域 52.3×44

![记一笔面板里的一组](choice--1.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 选项「JPY」 | 52.3×44 | 根 | 0/12/0/12 | 14px（无令牌）/21 · 600 | 白 `--color-white` | 墨 `--color-ink` | 1 墨 `--color-ink` | 控件圆角 `--radius-control` 10 |  |
| 2 | 选项「CNY」 | 56.1×44 | 58.3, 0 | 0/12/0/12 | 14px（无令牌）/21 · 600 | 墨 `--color-ink` | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |
| 3 | 选择框「其他币种 = 其他」 | 84×44 | 120.4, 0 | 0/28/0/12 | 16px（无令牌）/21 · 600 | 墨 `--color-ink` | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |
| 4 | 输入框「金额」 | 350×64 | -145.6, 48 | 0/12/0/12 |  |  | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 | 焦点环 2 蓝 `--color-accent`，外扩 2 |
| 5 | 选项「阿✓ 你」 | 60×67 | -89.6, 132 | 4/0/4/0 | 正文 `--text-body` 15/21 · 400 | 墨 `--color-ink` |  |  | 控件圆角 `--radius-control` 10 | 重复 ×3，间距 4 |
| 6 | 色块「阿✓」 | 40×40 | -79.6, 136 |  | 正文 `--text-body` 15/21 · 600 | 白 `--color-white` | 蓝 `--color-accent` |  | 圆形/全圆 | 阴影 rgba(0, 0, 0, 0) 0px 0px 0px 0px, rgba(0, 0, 0, 0) 0px 0px 0px 0px, rgb(255, 255, 255) 0px 0px 0px 2px, rgb(20, 24, 31) 0px 0px 0px 4px, rgba(0, 0, 0, 0) 0px 0px 0px 0px |
| 7 | 标签「✓」 | 18×18 | -53.6, 162 |  | 10px（无令牌）/10 · 600 | 白 `--color-white` | 墨 `--color-ink` | 2 面 `--color-surface` | 圆形/全圆 |  |
| 8 | 选项「阿✓ 你」 | 60×67 | -89.6, 223 | 4/0/4/0 | 正文 `--text-body` 15/21 · 400 | 墨 `--color-ink` |  |  | 控件圆角 `--radius-control` 10 | 重复 ×3，间距 4 |
| 9 | 色块「阿✓」 | 40×40 | -79.6, 227 |  | 正文 `--text-body` 15/21 · 600 | 白 `--color-white` | 蓝 `--color-accent` |  | 圆形/全圆 | 阴影 rgba(0, 0, 0, 0) 0px 0px 0px 0px, rgba(0, 0, 0, 0) 0px 0px 0px 0px, rgb(255, 255, 255) 0px 0px 0px 2px, rgb(20, 24, 31) 0px 0px 0px 4px, rgba(0, 0, 0, 0) 0px 0px 0px 0px |
| 10 | 标签「✓」 | 18×18 | -53.6, 253 |  | 10px（无令牌）/10 · 600 | 白 `--color-white` | 墨 `--color-ink` | 2 面 `--color-surface` | 圆形/全圆 |  |
| 11 | 选项「吃」 | 39.9×44 | -145.6, 335 | 0/12/0/12 | 14px（无令牌）/21 · 600 | 墨 `--color-ink` | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 | 重复 ×6，间距 6 |
| 12 | 输入框「说明」 | 270.3×44 | -145.6, 422 | 0/12/0/12 |  |  | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |
| 13 | 选项「拍小票」 | 71.7×44 | 132.7, 422 | 0/14/0/14 | 14px（无令牌）/21 · 600 | 墨 `--color-ink` | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |
| 14 | 文字按钮「更多」 | 27.8×44 | -145.6, 482 |  | 14px（无令牌）/21 · 600 | 蓝 `--color-accent` |  |  | 控件圆角 `--radius-control` 10 |  |

## 2. 选中

取自 [`ledger/ledger--add-expense`](../ledger/ledger--add-expense.md)；可点区域 52.3×44

![选中](choice--2.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 选项「JPY」 | 52.3×44 | 根 | 0/12/0/12 | 14px（无令牌）/21 · 600 | 白 `--color-white` | 墨 `--color-ink` | 1 墨 `--color-ink` | 控件圆角 `--radius-control` 10 |  |

## 3. 未选中

取自 [`ledger/ledger--add-expense`](../ledger/ledger--add-expense.md)；可点区域 56.1×44

![未选中](choice--3.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 选项「CNY」 | 56.1×44 | 根 | 0/12/0/12 | 14px（无令牌）/21 · 600 | 墨 `--color-ink` | 面 `--color-surface` | 1 边线（强） `--color-line-strong` | 控件圆角 `--radius-control` 10 |  |

## 不是令牌的值

- 字号：14px（变体 1 #1、变体 1 #2、变体 1 #11、变体 1 #13、变体 1 #14、变体 2 #1、变体 3 #1）
- 字号：16px（变体 1 #3）
- 字号：10px（变体 1 #7、变体 1 #10）
