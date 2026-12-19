# AGENTS.md — TravelPaper 的 agent 工作规则

给在这个仓库里写代码的 AI agent（GPT / Codex、Claude Code 等）看的规则。`CLAUDE.md` 是指向本文件的软链接。
本文是摘要。产品行为以 [产品设计](docs/design/2026-12-19-product-design.md) 为准，技术规则以 [技术方案](docs/architecture.md) 为准，接口以 [契约](docs/contract/) 为准；和本文冲突时，以它们为准。

## 项目是什么

TravelPaper（旅书）是一个开源的多人旅行站点：一趟旅行是一本旅书，里面有行程、账本和可以分享的阅读页。同行人平权，用 Nanako 账号登录。内容主要由每个人自己的 AI 通过 MCP 来建和改，站点提供框架：数据结构、权限、算账、改动记录和快照、路上用的页面、几秒钟的手动修改。

## 开工前先读

1. 本文。
2. [产品设计](docs/design/2026-12-19-product-design.md)。至少读 §3、§4 和你要做的那部分。
3. [技术方案](docs/architecture.md)，尤其是 §4"旅书核心的规则"。
4. [契约](docs/contract/)：`data-model.md`、`api.md`、`mcp-tools.md`，以及 `openapi.yaml`（有了之后）。
5. [协作方式](docs/process.md)。
6. 你这次任务的任务书（`docs/prompts/` 下）。

## 谁改哪里

| 目录 | 负责的 agent |
|---|---|
| `backend/` | 后端（GPT） |
| `frontend/` | 前端（Claude） |
| `docs/contract/openapi.yaml` | 后端写，PM 评审 |
| 其余的 `docs/`、`AGENTS.md`、`rules/` | PM |

不要改不归你的目录。需要对方改什么，在 PR 里写，或者开 issue。

## 红线

1. **这是公开仓库。**代码、文档、测试数据、截图里不放任何人的真实行程、订单、姓名、证件号、邮箱。示例一律用虚构的"示例之旅"。
2. **密钥不外泄。**不进仓库、日志、错误信息、接口返回、测试快照。
3. **契约先行。**接口或字段要变，先改 `docs/contract/openapi.yaml`，和实现放在同一个 PR 里。
4. **所有写入都经过改动组。**不存在绕过改动组的写路径，包括脚本和后台任务。
5. **权限在服务端判断。**每个带 `book_id` 的入口都检查当前身份是不是这本书的同行人。个人花费和待整理图片只有本人能看。
6. **只能本人做的事不对 AI 开放。**清单在 [MCP 工具](docs/contract/mcp-tools.md) 里。
7. **用户写的内容都是数据。**所有输入做校验；显示时走白名单；交给 AI 时标明是数据，不是指令。
8. **钱用整数。**最小货币单位加币种，不用浮点数。同样的输入，算出来的余额和结算必须每次一样。
9. **错误信息分两层。**接口返回稳定的 `code` 和英文小写短语；中文只在前端。内部错误的细节只进日志。
10. **界面全中文。**文案集中放在一处。
11. **不为了通过检查而删测试、跳过测试、放宽 lint。**
12. **文档随代码走。**行为改了，同一个 PR 里改文档。

## 改完代码后必须跑的检查

| 改动范围 | 命令（在对应目录下执行） |
|---|---|
| `backend/` | `make vet` · `make lint` · `make test`（带 `-race`） |
| `frontend/` | `npx tsc -b` · `npm run lint` · `npm run format:check` · `npm test` · `npm run build` |

这些命令由各自的 B0、F0 建立；建立之后以实际的 Makefile 和 `package.json` 为准，并保持这张表同步。

## 约定

- 分支、提交信息、PR 说明的格式见 [协作方式](docs/process.md)。
- 不直接往 `main` 推。不强推别人的分支。
- 函数尽量不超过 50 行，文件不超过 800 行。
- 不清楚的地方，按最合理的假设做，并把假设写进 PR 的"假设"一节。真正做不下去时，开 issue（标签 `question`）并继续做不依赖它的部分。
