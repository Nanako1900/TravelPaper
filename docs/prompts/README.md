# 提示词

这里放给各个 agent 的提示词。由 PM 维护，改动都走 PR，所以每一版都能在历史里找到。

## 后端（给 GPT）

| 文件 | 是什么 | 什么时候用 |
|---|---|---|
| [backend/00-lead.md](backend/00-lead.md) | 长期提示词：角色、怎么编排子代理、判断原则、质量门槛、交付格式 | 每次开新的后端会话 |
| [backend/subagents.md](backend/subagents.md) | 子代理的分工表和简报的写法 | 后端负责人派活时自己读 |
| [backend/B0-foundation.md](backend/B0-foundation.md) | 里程碑 0：脚手架、CI、`openapi.yaml` | 现在 |
| [backend/B1-core.md](backend/B1-core.md) | 里程碑 1：登录、旅书、同行人、行程、改动组 | B0 合并之后 |
| [backend/B2-ledger.md](backend/B2-ledger.md) | 里程碑 2：账本、结算、退税 | B1 之后 |
| [backend/B3-ai-history.md](backend/B3-ai-history.md) | 里程碑 3：MCP、AI 改动的成组与确认、快照、对比 | B2 之后 |
| [backend/B4-attachments.md](backend/B4-attachments.md) | 里程碑 4：附件、待整理、配图 | B3 之后 |
| [backend/B5-book.md](backend/B5-book.md) | 里程碑 5：页面、手记、只读链接、导出、部署 | B4 之后 |
| [backend/B8-album.md](backend/B8-album.md) | 共享图册 | 已完成 |
| [backend/B9-app-session.md](backend/B9-app-session.md) | 给原生 App 的会话、邀请的通用链接 | 做 iOS 之前 |

### 怎么发给 GPT

GPT 能读这个仓库时，发下面这段就够了，把 `B0-foundation` 换成当次的任务书：

```
你是 TravelPaper 后端的负责人。仓库：https://github.com/Nanako1900/TravelPaper

请先完整阅读 docs/prompts/backend/00-lead.md，按它"开工前先读"列出的顺序读完相关文档，
然后执行 docs/prompts/backend/B0-foundation.md 这份任务书。

请使用多个子代理并行完成，分工和简报的写法见 docs/prompts/backend/subagents.md。
完成后在仓库里开一个 PR，并用中文向我简短汇报：做完了什么，有哪些假设需要我确认，下一步建议做什么。
```

GPT 读不到仓库时，把 `00-lead.md` 和当次任务书的全文依次贴给它，并把 `AGENTS.md`、`docs/architecture.md`、`docs/contract/` 下的文件作为附件一起给。

### 一个里程碑的来回

1. 所有者把当次的提示词发给 GPT。
2. GPT 开 PR。
3. 所有者让 PM 评审这个 PR。PM 对照契约和任务书的验收清单，把意见写在 PR 上。
4. 所有者把 PM 的意见转给 GPT："请处理 PR 上的评审意见"。
5. 评审通过，所有者合并。
6. PM 根据这一轮发现的问题更新 `00-lead.md`，并写下一个里程碑的任务书。

## iOS（给 Codex）

| 文件 | 是什么 | 什么时候用 |
|---|---|---|
| [ios/00-lead.md](ios/00-lead.md) | 长期提示词：角色、先读什么、外观怎么对齐、质量门槛、交付格式 | 每次开新的 iOS 会话 |
| [ios/I0-foundation.md](ios/I0-foundation.md) | 里程碑 I0：工程、主题与组件库、接口客户端、登录、我的旅书、CI | [B9](backend/B9-app-session.md) 合并之后 |

设计和里程碑表见 [原生 iOS App](../design/2026-12-21-ios-app.md)。I1 之后的任务书在上一个里程碑评审完后再写。

Codex 要在装有 Xcode 的 Mac 上运行。发下面这段，把 `I0-foundation` 换成当次的任务书：

```
你是 TravelPaper 原生 iOS App 的负责人。仓库：https://github.com/Nanako1900/TravelPaper

请先完整阅读 docs/prompts/ios/00-lead.md，按它"开工前先读"列出的顺序读完相关文档，
然后执行 docs/prompts/ios/I0-foundation.md 这份任务书。

完成后在仓库里开一个 PR，并用中文向我简短汇报：做完了什么，有哪些假设需要我确认，
哪些要我在真机上看，下一步建议做什么。
```

## 前端（给 Claude 的子代理）

前端的任务由 PM 直接派给子代理，不经过所有者。派活时用的简报不单独存档，它的依据是 `AGENTS.md`、[界面规范](../design/ui.md)、契约和 [协作方式](../process.md) 里的里程碑表。

## 改动记录

| 日期 | 改了什么 |
|---|---|
| 2026-12-19 | 第一版：`00-lead.md`、`subagents.md`、`B0-foundation.md`、`B1-core.md` |
| 2026-12-19 | B0、B1 升到 v1.1：跟上契约 v0.2。服务端不生成中文句子；动作型请求也校验版本；`openapi.yaml` 要包含组合结构，并对照前端的临时类型 |
| 2026-12-19 | 第一次的 B0（PR #3）没有合并，后端从头重做。`00-lead.md` 升到 v2，加了"工作纪律"；`B0-foundation.md` 升到 v2，把评审里发现的问题写成了具体的验收项 |
| 2026-12-19 | B1 升到 v2：B0 评审（PR #13）留下的事放在开头；否决 AI 私有暂存；Issue #10 的结论；分三个 PR 交；验收加上和前端联调 |
| 2026-12-19 | 写了 B2 到 B5。`00-lead.md` 加"连续执行"：后端一路做完，不在 PR 之间等评审。B1 升到 v3：Nanako 登录是 OAuth 2.0 不是 OIDC，写明接入方式和配置 |
| 2026-12-21 | 加 iOS：`ios/00-lead.md`、`ios/I0-foundation.md`；后端加 `B9-app-session.md`（给原生 App 的会话和通用链接） |
