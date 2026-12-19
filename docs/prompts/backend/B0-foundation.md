# B0 地基（任务书）

> 给 GPT，接在 [00-lead.md](00-lead.md) 之后。
> 版本：v1.1（2026-12-19）。分支：`backend/b0-foundation`。

---

这是后端的第一个任务。目标有两个：让后端能跑起来并有完整的检查流程；把契约落成 `openapi.yaml`，让前端可以照着它开发。

这个里程碑不实现任何业务功能。它做得好不好，看的是后面每个里程碑是不是都能直接在上面加东西而不用返工。

## 要交付的东西

### 1. 后端脚手架

- `backend/` 下一个能编译、能启动的 Go 服务。目录结构由你定，要能容纳 [subagents.md](subagents.md) 里的各个模块，并且让"三个入口共用一个核心"这件事在结构上一目了然（技术方案 §1）。
- 配置从环境变量读取，仓库里有 `.env.example`。启动时校验配置，缺了必需的项就报错退出。
- 结构化日志，每个请求有请求标识。
- 统一的错误返回，格式和错误码按 `docs/contract/api.md`。内部错误不向外泄露细节。
- `GET /api/v1/healthz`：进程活着就返回 200。`GET /api/v1/readyz`：数据库连得上才返回 200。
- 收到终止信号时平稳关闭。
- `STATIC_DIR` 有值时，在根路径提供这个目录里的静态文件，找不到的路径返回 `index.html`，供前端的单页应用使用。

### 2. 数据库

- 迁移工具和迁移的目录结构。迁移能上能下。
- 第一个迁移只建不属于任何业务模块的基础设施。业务表留给 B1。
- `docker compose` 能起一个本地的 PostgreSQL，`make db-up`、`make migrate` 可用。

### 3. 检查流程

- `Makefile`：`make run`、`make vet`、`make lint`、`make test`（带 `-race`，不需要数据库）、`make test-integration`（需要数据库）、`make openapi-lint`。
- `.github/workflows/backend.yml`：`backend/` 或 `docs/contract/` 有改动时，跑 vet、lint、单元测试、集成测试、契约校验。
- lint 的规则集由你定，偏严格。

### 4. 契约：`docs/contract/openapi.yaml` v0.1

这是这个里程碑最重要的产出。

- OpenAPI 3.1。把 `docs/contract/api.md` 里**里程碑 1** 的接口全部写完整：路径、参数、请求体、每种返回、每种错误。
- 把 `docs/contract/data-model.md` 里里程碑 1 用到的实体写成可复用的结构：`User`、`Book`、`Member`、`Day`、`Item`（含 `transport` 和 `stay`）、`Leg`、`Booking`、`ChangeSet`、`Attention`，以及 `Money`、`MoneyRange`、错误结构、列表结构，和 `data-model.md`"组合结构"一节里的全部结构。
- 里程碑 2 到 5 的接口先只列出路径、方法和一句说明，结构留到对应的里程碑再写。
- 每个字段写清：类型、是否必填、是否可空、长度或取值范围、是否只读。前端会用它生成类型和 mock，所以这些信息缺了，前端就只能猜。
- 每个接口至少一个示例。示例数据用虚构的"示例之旅"。
- 前端已经按 `data-model.md` 手写了一份临时的类型，在 `frontend/src/api/types.ts`（合并后可见）。写的时候对照一遍；你认为契约该和它不一样的地方，在 PR 里逐条说明，因为前端要跟着改。
- 公共的约定用可复用的组件表达：`If-Match`、`X-Change-Set`、`Idempotency-Key`、`X-TP-CSRF`、分页、错误。
- `data-model.md` 和 `api.md` 里没写清的细节由你定，并在 PR 的"假设"里列出来。发现它们之间有矛盾，或者照着做会有问题，同样列出来，并给出你的建议。

### 5. 改动组的设计说明

改动组是所有写入的地基，B1 一开始就要实现它。在 B0 里先把设计写下来，放在 `backend/docs/changes.md`：

- 表结构的草案。
- 核心接口的草案：一次写入怎么开启或加入一个改动组，怎么记录改之前和改之后，怎么撤回，怎么处理等确认。
- 业务模块要怎样接入，才能保证没有绕过改动组的写路径。最好是结构上做不到绕过，而不是靠自觉。
- 和快照的关系：里程碑 3 要在"每组 AI 改动之前"自动存快照，现在的设计要给它留好位置。

这份说明不需要长，但要让 PM 和 B1 的子代理看完就知道怎么写。

### 6. 回填技术方案

把你做的技术选择填进 `docs/architecture.md` 的 §10，每项一行理由。这是本任务里你唯一要改的 `docs/` 下非契约的文件。同时把 `AGENTS.md` 里后端的检查命令核对一遍，和实际的 `Makefile` 不一致的地方在 PR 里指出来。

## 建议的分工

| 波次 | 谁 | 做什么 |
|---|---|---|
| 1 | 你 | 目录结构、配置、日志、错误返回、健康检查、`Makefile` |
| 1 | 契约子代理 | `openapi.yaml` |
| 1 | 存储子代理 | 迁移工具、compose、基础迁移 |
| 2 | 你 | 改动组的设计说明；CI；把三部分合到一起 |
| 3 | 评审子代理 | 按下面的验收清单检查，并且站在前端的角度把 `openapi.yaml` 读一遍：有没有哪个字段的类型或可空性没说清 |

## 验收清单

- [ ] 全新克隆之后，按 `backend/README.md` 的步骤能在本地跑起来。
- [ ] `make vet`、`make lint`、`make test`、`make test-integration`、`make openapi-lint` 全部通过。
- [ ] CI 是绿的。
- [ ] `openapi.yaml` 里里程碑 1 的每个接口都有完整的请求、返回、错误和示例。
- [ ] `openapi.yaml` 里的每个字段都能在 `data-model.md` 里找到对应，对不上的地方都在 PR 里列出来了。
- [ ] 错误返回的格式和 `api.md` 一致，并且有测试。
- [ ] 日志里没有配置里的密钥。
- [ ] 仓库里没有任何真实的人名、行程、订单。
- [ ] `backend/docs/changes.md` 写完了。
- [ ] 技术方案 §10 填完了。

## 这次不做

登录、任何业务表、任何业务接口的实现、MCP。它们在 B1 和之后。
