# 协作方式

> **状态**：v0.2（2026-12-22）。开发改由 Multica 上的小队来做，不再由所有者在几个会话之间转发提示词。

## 谁负责什么

任务在 Multica 的 TravelPaper 项目里，issue 指派给小队，由 delivery-lead 派活。每个角色用哪个模型在 Multica 里设，不写在这里。

| 角色 | 负责 |
|---|---|
| 所有者（Nanako） | 定方向，确认需求和契约，合并 PR，部署，App 的签名和上传 TestFlight，真机验收 |
| delivery-lead | 判断规模，写需求和验收标准，拆任务，派活，核对证据，向所有者汇报。不写代码 |
| backend-engineer | `backend/` 的全部代码；先提契约再实现 |
| frontend-engineer | `frontend/` 的全部代码 |
| ios-engineer | `ios/` 的全部代码。设计见 [原生 iOS App](design/2026-12-21-ios-app.md) |
| code-reviewer | 独立审查每个 PR，给出通过或退回。涉及登录、权限、个人信息、上传、密钥、新依赖时加做安全审查。不改被审的代码 |
| qa-engineer | 按验收标准实际运行，逐条给出通过、不通过或未验证 |

| 目录 | 谁可以改 |
|---|---|
| `backend/`、`.github/workflows/backend*.yml` | backend-engineer |
| `frontend/`、`.github/workflows/frontend*.yml` | frontend-engineer |
| `ios/`、`.github/workflows/ios*.yml` | ios-engineer |
| `ops/`、`.github/` 的其余文件、`docker-compose.coolify.yml` | backend-engineer 提，所有者确认 |
| `docs/contract/`、`rules/` | backend-engineer 提，所有者确认。别的角色要改动就在 issue 里提 |
| `docs/design/`、`docs/architecture.md`、`docs/process.md`、`docs/prompts/`、`AGENTS.md` | 所有者定。agent 只在任务点名时改，同样走 PR |

自己的改动让某份文档过时了，在同一个 PR 里改那一处，不受上表限制。

### 任务书里的旧称呼

`docs/prompts/` 是以前按「所有者转发提示词」写的，内容仍然有效，称呼照下表读：

| 任务书里写的 | 现在是谁 |
|---|---|
| PM，PM（Claude） | 写需求、拆任务、派活：delivery-lead。评审 PR：code-reviewer。确认设计和契约：所有者 |
| GPT，后端 Codex | backend-engineer |
| Codex，iOS Codex | ios-engineer |
| 前端 agent，Claude 的子代理 | frontend-engineer |

### 什么时候先问人

小的分歧按最合理的假设做，写进 PR 的「假设」。下面几种先在 issue 里问所有者，等到回答再做：

- 需求有两种以上合理的解释，结果差别大。
- 不兼容的契约改动，会丢数据的迁移，权限或登录规则的变化。
- 新增付费服务或重大依赖，任何生产环境上的操作。
- 同一个问题返工两轮还没解决。

## 一切经过 GitHub

- `main` 只通过 PR 进入。不直接往 `main` 推代码。
- 分支名：`backend/<里程碑>-<主题>`、`frontend/<里程碑>-<主题>`、`ios/<里程碑>-<主题>`、`docs/<主题>`。例如 `backend/b1-core`。
  没有里程碑的任务用 `<目录>/<主题>`。
- 一个任务一位负责人、一个分支、一个 PR；太大就拆成几个，每个都能独立通过检查。iOS 例外：尽量攒成一次大的更新。
- 提交信息：`<type>: <description>`，`type` 取 `feat` `fix` `refactor` `docs` `test` `chore` `perf` `ci` 之一。
- 派活、提问和交接在 Multica 的 issue 里；代码、评审结论和契约改动留在 GitHub。仓库是公开的：Multica 里的私人内容不抄进 PR 或 GitHub issue。
- PR 要有 code-reviewer 针对最新提交的「通过」，由所有者合并。审查之后又改了代码，要复审新的部分。

## 风险分级

每个 PR 都跑 `gate`（`.github/workflows/gate.yml`）：按改到的目录跑对应的检查，并判断风险，写在运行页的摘要里。`main` 只接受 `gate` 通过的 PR。等级只看路径和行数（`.github/scripts/risk.py`），不看 PR 里怎么说。

| 等级 | 是什么 | 谁放行 |
|---|---|---|
| 低 | 只改已有的 `frontend/src/copy/*.ts`（测试除外）和 `frontend/src/` 下的 `.css`，合计不超过 120 行 | 审查员通过后自动合并（开关打开时，每天最多 5 个），否则所有者 |
| 中 | 其余 | 所有者 |
| 高 | 契约、数据迁移、账本、登录、改动组和后端配置、网页的账本算法、App 的登录和本机数据、检查、部署、备份、协作规则 | 所有者。code-reviewer 加做安全审查；有数据迁移的，部署前先单独备份一次 |

自动合并的开关、运维和备份见 [ops/README.md](../ops/README.md)。

## PR 里要写什么

```
## 做了什么
## 契约改动        （没有就写"无"）
## 假设            （不确定的地方按什么做的）
## 没做的          （本里程碑里推后的，为什么）
## 怎么验证的      （跑了哪些命令，结果如何）
## 给对面的话      （后端写给前端，或前端写给后端）
```

## 契约怎么改

后端、网页和 App 都按 `docs/contract/` 干活，所以它不能悄悄变。

1. 要改接口或字段，先改 `openapi.yaml`，和实现放在同一个 PR 里。
2. PR 标题带 `[contract]`，并在"契约改动"里逐条列出：加了什么、改了什么、删了什么、会不会让已有的调用出错。
3. 不兼容的改动要在 PR 里说明为什么非改不可，并先在 issue 里得到所有者确认。
4. 网页或 App 需要后端没有的东西时，在任务的 issue 里提出来，由 delivery-lead 安排。
5. 契约合并后，网页和 App 各自重新生成类型、补上新错误码的文案。delivery-lead 为两端各建一个任务，不要漏。

## 里程碑

下表是第一版的里程碑，都已经做完，留作记录。当时前后端按同一张表推进。同一个里程碑里，前端先用 mock 开发，后端的接口合并后再接真的。

| 里程碑 | 后端 | 前端 | 做完能怎样 |
|---|---|---|---|
| 0 地基 | B0：脚手架、CI、数据库迁移基线、`openapi.yaml` v0.1 | F0：脚手架、设计令牌、应用骨架、按原型做出各屏（mock 数据） | 两边都能跑起来，契约定下来 |
| 1 核心 | B1：登录、旅书、同行人、邀请和认领、行程、路段、预订、改动组和撤回、回收站 | F1：登录、我的旅书、开书、邀请和认领、今天、行程编辑、预订清单、动态 | 几个人能一起排一份行程 |
| 2 账本 | B2：记账、分摊、汇率、余额、结算、退税字段和清单、CSV | F2：记一笔、余额、结算、退税清单 | 能记账、算清、结清 |
| 3 AI 与历史 | B3：MCP 的授权和全部工具、成组和等确认、快照、定稿、对比、恢复 | F3：连接 AI、动态里的 AI 改动、历史与对比 | 用自己的 AI 建一整本书，改动能对比能回退 |
| 4 图片 | B4：附件、待整理、凭证、配图、规则资料接口 | F4：拍一张、待整理、凭证全屏、配图、退税提示 | 拍照和截图成为主要的录入方式 |
| 5 旅书 | B5：页面、手记、只读链接、导出、部署文档 | F5：阅读页、页面编辑、手记、分享、导出 | 一本能分享、能带走的书 |

改动组是所有写入的基础，在里程碑 1 就要做进去，不能留到里程碑 3 再补。AI 能改和改动能对比必须在同一个里程碑上线。

## 做完的标准

一个 PR 算做完，要同时满足：

- 对应目录的全部检查通过（见 `AGENTS.md`）。
- 新的行为有测试。权限相关的行为有"别人来访问"的反面测试。
- `openapi.yaml` 和实现一致。
- 文档随代码改了。
- PR 说明按上面的格式写全。
- 没有真实的行程、订单、姓名和任何密钥。
