# AGENTS.md — TravelPaper 的 agent 工作规则

给在这个仓库里写代码的 AI agent 看的规则，不管用的是哪家的模型。`CLAUDE.md` 是指向本文件的软链接。
本文是摘要。产品行为以 [产品设计](docs/design/2026-12-19-product-design.md) 为准，技术规则以 [技术方案](docs/architecture.md) 为准，接口以 [契约](docs/contract/) 为准；和本文冲突时，以它们为准。

## 项目是什么

TravelPaper（旅书）是一个开源的多人旅行站点：一趟旅行是一本旅书，里面有行程、账本和可以分享的阅读页。同行人平权，用 Nanako 账号登录。内容主要由每个人自己的 AI 通过 MCP 来建和改，站点提供框架：数据结构、权限、算账、改动记录和快照、路上用的页面、几秒钟的手动修改。

## 开工前先读

1. 本文。
2. [产品设计](docs/design/2026-12-19-product-design.md)。至少读 §3、§4 和你要做的那部分。
3. [技术方案](docs/architecture.md)，尤其是 §4"旅书核心的规则"。
4. [契约](docs/contract/)：`data-model.md`、`api.md`、`mcp-tools.md`，以及 `openapi.yaml`（有了之后）。
5. [协作方式](docs/process.md)。
6. 你这次任务的说明：Multica 上的 issue，以及它指到的任务书（`docs/prompts/` 下）。任务书里的「PM」「GPT」「Codex」是以前的分工，现在是谁见 [协作方式](docs/process.md)。

## 谁改哪里

| 目录 | 负责的 agent |
|---|---|
| `backend/` | backend-engineer |
| `frontend/` | frontend-engineer |
| `ios/` | ios-engineer |
| `ops/`、`docker-compose.coolify.yml`、`.github/`（各端自己的工作流归各端） | backend-engineer 提，所有者确认 |
| `docs/contract/openapi.yaml` | backend-engineer 写，所有者确认 |
| `docs/contract/` 的其余文件、`rules/` | backend-engineer 提，所有者确认 |
| `docs/design/`、`docs/architecture.md`、`docs/process.md`、`docs/prompts/`、`AGENTS.md` | 所有者定；agent 只在任务点名时改，同样走 PR |

不要改不归你的目录。需要对方改什么，在任务的 issue 里写清要谁做什么，由 delivery-lead 安排。唯一的例外是红线 12：你的改动让哪份文档过时了，就在同一个 PR 里改那一处。

合并到 `main`、部署、App 的签名和上传 TestFlight 只由所有者来做。唯一的例外是低风险 PR 的自动合并，规则见 [协作方式](docs/process.md)「风险分级」；agent 不自己合并。

## 红线

1. **这是公开仓库。**代码、文档、测试数据、截图里不放任何人的真实行程、订单、姓名、证件号、邮箱。示例一律用虚构的"示例之旅"。
2. **密钥不外泄。**不进仓库、日志、错误信息、接口返回、测试快照。
3. **契约先行。**接口或字段要变，先改 `docs/contract/openapi.yaml`，和实现放在同一个 PR 里。
4. **所有对旅书内容的写入都经过改动组。**脚本和后台任务也一样。仅技术方案 §4.3 明列的非内容操作例外，例外不得改写旅书内容。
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
| `ios/` | `ios/scripts/quick.sh`（编译和单元测试），加上改到的页面的界面测试。整套只在大更新时跑，见 `ios/README.md`「检查」 |
| `ops/`、`.github/` | `actionlint` · `ops/backup/test.sh`（要 Docker）· `python3 -m unittest discover -s .github/scripts -p 'test_*.py'` |

以实际的 Makefile、`package.json` 和 `ios/scripts/` 为准，并保持这张表同步。

## 约定

- 分支、提交信息、PR 说明的格式见 [协作方式](docs/process.md)。
- 不直接往 `main` 推。不强推别人的分支。
- 函数尽量不超过 50 行，文件不超过 800 行。
- 不清楚的地方，按最合理的假设做，并把假设写进 PR 的"假设"一节。真正做不下去时，在任务的 issue 里问，并继续做不依赖它的部分。要先问人的几种情况见 [协作方式](docs/process.md)。
