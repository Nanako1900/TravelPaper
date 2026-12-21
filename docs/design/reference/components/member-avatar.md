# 同行人头像

> ui.md §6：圆形，名字的第一个字，底色按 Member.color

## 1. 叠放的一组（今天页头）

取自 [`reading/today--before`](../reading/today--before.md)

![叠放的一组（今天页头）](member-avatar--1.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 色块「阿」 | 30×30 | 根 |  | 标签 `--text-label` 12/17 · 600 | 白 `--color-white` | 蓝 `--color-accent` | 2 底色 `--color-ground` | 圆形/全圆 |  |
| 2 | 色块「小」 | 30×30 | 22, 0 |  | 标签 `--text-label` 12/17 · 600 | 白 `--color-white` | 头像色 1 `--color-member-1` | 2 底色 `--color-ground` | 圆形/全圆 |  |
| 3 | 色块「团」 | 30×30 | 44, 0 |  | 标签 `--text-label` 12/17 · 600 | 白 `--color-white` | 头像色 2 `--color-member-2` | 2 底色 `--color-ground` | 圆形/全圆 | 不透明度 0.6 |

## 2. 单个（已登录）

取自 [`reading/today--before`](../reading/today--before.md)

![单个（已登录）](member-avatar--2.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 色块「阿」 | 30×30 | 根 |  | 标签 `--text-label` 12/17 · 600 | 白 `--color-white` | 蓝 `--color-accent` | 2 底色 `--color-ground` | 圆形/全圆 |  |

## 3. 单个（未认领，半透明）

取自 [`reading/today--before`](../reading/today--before.md)

![单个（未认领，半透明）](member-avatar--3.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 色块「团」 | 30×30 | 根 |  | 标签 `--text-label` 12/17 · 600 | 白 `--color-white` | 头像色 2 `--color-member-2` | 2 底色 `--color-ground` | 圆形/全圆 | 不透明度 0.6 |

## 4. 列表里（账本·每个人）

取自 [`ledger/ledger--default`](../ledger/ledger--default.md)

![列表里（账本·每个人）](member-avatar--4.png)

| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 色块「阿」 | 30×30 | 根 |  | 标签 `--text-label` 12/17 · 600 | 白 `--color-white` | 蓝 `--color-accent` | 2 底色 `--color-ground` | 圆形/全圆 |  |

## 不是令牌的值

没有。
