# 改动组写入设计

这是 B1 的实现草案。B0 只提供 `core.Actor`、领域错误和幂等基础表。行为依据[技术方案 §4](../../docs/architecture.md)、[产品设计 §9.4](../../docs/design/2026-12-19-product-design.md)和 [OpenAPI](../../docs/contract/openapi.yaml)。封组期限、AI 暂存和恢复版本的取法待 [#10](https://github.com/Nanako1900/TravelPaper/issues/10) 确认。

## 1. 存储

标识用 UUID v7，时间戳用 `timestamptz`。每组只属于一本书。索引都从访问时的书或组开始。

| 表 | 字段和约束 |
|---|---|
| `tp_change_sets` | `id` 主键，`book_id`，`user_id`、`member_id`、`via`、可空的 `ai_connection_id` 和 `client_name`，可空的 `session_digest`、`summary` 和 `pre_snapshot_id`，`created_at`、`last_write_at`、可空的 `sealed_at`，`op_count`、`delete_count`、`requires_hold`、`status`。按 `(book_id, created_at DESC, id DESC)` 读动态。同一 AI 行动者、书、会话摘要只有一个未封组，使用部分唯一索引。 |
| `tp_change_operations` | `id` 主键，`change_set_id` 外键，`seq`，`entity`、`entity_id`、`action`，可空的 `title`，`before_json`、`after_json`、`fields` 为 JSONB，`before_version`、`after_version` 为 bigint，`created_at`。唯一键 `(change_set_id, seq)`。新建前镜像为 SQL NULL、版本为 0，删除后仍有墓碑和版本。Day 用书与日期寻址，首次写时分配稳定的内部标识。 |
| `tp_change_reversals` | `original_op_id` 主键和唯一的 `inverse_op_id` 都引用操作，记录成功撤回的对应关系。失败不占位。 |
| `tp_trash` | `delete_op_id` 主键，`book_id`、`entity`、`entity_id`、`deleted_version`、`deleted_by_member_id`、`deleted_at`、`expires_at`、可空的 `restored_at`。同一实体至多一条未恢复的有效记录。 |
| `tp_idempotency_keys` | 沿用 [0001](../migrations/0001_infrastructure.up.sql)。`(actor_scope, key_hash)` 主键，另存 `request_hash`、响应状态与可空的正文、可空的组标识、创建和到期时间。 |

操作只追加。网页单次保存的 `summary` 为 null。MCP 只在组开放时用 `describe_change` 更新说明。封组后只变更状态，`ops[].reverted` 由逆操作关联计算。公开状态限于 `applied`、`held`、`partially_reverted`、`reverted`、`discarded`。内部暂存的 `status IS NULL` 不出现在动态里。列表按序截前 20 条，详情给出全部。投影先按权限过滤私有数据，包括标题、字段差异、计数和快照，严禁把内部镜像直接返回。

## 2. 唯一的写入口

网页、MCP、脚本和后台任务都提交类型化命令。只读链接没有写权限。包 `internal/changes` 提供下列接口，业务模块只能读允许的投影、验证业务约束和构造意图。

```go
// 拟议接口。Request 含 Actor、BookID、SessionDigest、GroupID、幂等键和已校验的请求指纹。
Write(ctx, req, command) (Outcome, error)
Revert(ctx, req, groupID, opIDs) (RevertResult, error)
Confirm(ctx, req, groupID) (ChangeSet, error)
Discard(ctx, req, groupID) (ChangeSet, error)

// 仅包内事务句柄可调用。Record 的输入由引擎按锁定行或暂存视图生成。
beginOrJoin(tx, req) (group, error)
record(tx, group, before, after, action) (operation, error)
apply(tx, operation) error
```

1. `cmd/travelpaper` 只把写连接池注入引擎。业务模块拿不到原始池、事务或通用的 SQL 执行接口。把写 SQL 放在 `internal/changes/internal/writer`，利用 Go 的 `internal` 规则限制导入。读模块使用只授予 SELECT 的数据库角色，运行时写角色无 DDL 权限，迁移用独立角色。
2. B1 的 CI 增加包依赖检查。用 `go list -deps -json ./...` 检查业务包和脚本的直接导入，禁止 pgx、database/sql、池工厂和 writer。另查 SQL 文件和 Go 字符串，业务表写语句只准在 writer，迁移只做结构变更。用故意越界的包和只读角色写入测试证明两层限制有效。
3. 引擎开短事务，重查账号、有效同行人、同书关联、AI 范围、本人专属动作、个人数据及归档规则。开书或加入时先核创建权限或有效邀请，预分配需要的标识，在同一事务建立成员关系。只读访问、登录和注销不写旅书。
4. 所有入口（含封组任务、撤回和确认）依次锁幂等键、书、组、按键排序的目标行，无需的锁直接略过。不存在的日期和新实体靠书锁和唯一约束防并发创建。锁后复核权限，已有实体比较读到的版本，Day 从 0 开始。过时返回 409 `version_conflict`，`details.current` 只给当前可读的实体。移除和删书还需校验另一位有效同行人的独立批准。
5. 从锁定数据构造前后镜像，按原版加一，设置 `updated_by_member_id`，写入操作。立即生效的写入同时用 `WHERE book_id = … AND id = … AND version = …` 更新实体并检查行数。实体、组、操作、回收站、快照和幂等结果一起提交。任一步失败整体回滚，多次请求之间不保留事务。

## 3. 跨请求追加与重试

网页默认一次保存一组，立即生效。下次带返回的 `X-Change-Set` 才追加。开书、接受邀请和组控制动作不能指定追加目标。MCP 由服务端按书、行动者和会话摘要定位组，首次写入创建，后续调用增加 `seq`。连接与会话标识不进日志。

追加必须同时匹配书、账号、同行人、来源和 AI 连接，MCP 还要匹配会话。越权返回 403。锁住组后按数据库时间检查，空闲满 10 分钟、创建满 60 分钟、累计一万条操作或会话结束时封组。撤回已生效的组也会封组。显式追加到已封组返回 422 `rule_violation`，规则为 `change_set_closed`。MCP 自动另开新组。封组任务和新调用使用同一把组锁。

POST 带 `Idempotency-Key` 时，以账号、来源及 AI 连接的摘要为作用域。键只存摘要。请求指纹覆盖方法、规范化目标和查询、正文、版本、所选组及会话上下文，区分省略和显式 null。用作用域与键派生事务级 advisory lock，使两个首次请求串行。校验当前读取权限后、检查旧版本或创建新组前查重。

- 24 小时内同键同指纹复用首次提交的状态、正文及 `X-Change-Set`，仍生成新的请求标识。204 正文为 SQL NULL。无写入时组标识为 NULL。
- 同键换内容或目标返回 422 `rule_violation`，规则为 `idempotency_key_reused`。超时后在锁内替换。事务失败不消耗键。私有响应要重新检查访问权。登录态凭证、邀请密钥和原始会话标识不存入幂等表。

会话动作由身份模块处理，不创建组。开发登录首次以本地实例的开发登录作用域查键，把名字写入请求指纹，另在会话记录关联键摘要。同键同名重试只有携带首次创建且仍有效的 cookie 时才返回 204，沿用提交者已有的 cookie。注销用原会话摘要限定作用域，注销后仅保留 24 小时的重试校验摘要，必须匹配原会话、CSRF 和键才能重放清除 cookie 的 204。没有凭据返回 401，不能凭键取得会话。普通业务重试失去权限时返回 403 或隐匿资源的 404，不能读取旧正文。

## 4. AI 暂存、等确认与快照

多次调用可能在最后一条才达到阈值。建议整组先写操作表，业务表和回收站都保持原状。新建时即分配正式 UUID，按操作顺序在原数据上叠加暂存值和虚拟版本。只有原连接的原会话能用这个视图继续读写，其他人读已提交的实体。本人可在网页查看等确认的明细。

- 连接设置了先确认、操作 **超过 30 处**、删除 **至少 5 条** 或触及已结清的账，任一命中就永久置 `requires_hold = true`。本次及后续写返回 202 `HeldResult` 和组标识。此时仍可在原会话追加，暂存组不出现在动态、详情和待办中。
- 封组事务固定 `sealed_at`、操作序列和说明。需要确认时才发布 `held`、明细和提醒，表约束为 `CHECK (status IS DISTINCT FROM 'held' OR sealed_at IS NOT NULL)`。未达到条件的组在封组时重查权限和目标版本并自动应用。若目标已变化则转为 `held`，保留明细。任何已发布的 AI 组都不能再追加。
- 只允许原授权本人在网页确认或丢弃，AI 返回 403 `human_only`，其他人返回 403 `forbidden`。按 §2 顺序加锁，尚未封组返回 422 `change_set_open`，已非待确认状态返回 422 `not_held`。丢弃只标记 `discarded`。确认要重新验证书、本人和连接权限，在锁定的实体上按序重演，每一步核对原版本和约束。目标变化则整组回滚并保留 `held`，返回 422 `held_target_changed`。成功才标记 `applied`。两种动作返回原组标识。
- B3 给引擎注入 `BeforeChange(tx, bookID, groupID, kind)`。AI 首条操作入库前在同一书锁、同一事务读已生效的整书 JSON，附件只存引用。按组唯一写入 `tp_snapshots` 的 `auto_ai` 记录并回填 `pre_snapshot_id`。空书从空文档开始。重试、追加和确认均不重复保存。另在每天首次实际变更、整版恢复或导入前调用同一钩子。按书的时区分日。存快照失败阻止本次写入。

## 5. 撤回与回收站

任一有效同行人都能撤回其有权操作的共享内容，AI 另受工具范围和本人权限限制。先封原组，选择所有或指定的已生效操作，逐实体按 `seq` 倒序处理。锁定当前行，要求版本等于最近选中操作的 `after_version` 且没有成功撤回记录。即使文本改回原样，版本增加也算被改过。

同一实体连续多次修改时，先检查最新版本，再沿 `before_version → 上一条 after_version` 回溯。只接受连续、已选中且未撤过的链。用事务内的新版本逐次写逆操作，版本始终递增。链中有未选中或外部的后来改动、目标已清理、墓碑不匹配时，相关条目标记 `skipped / changed_since`，不覆盖别人的更新。

| 原操作 | 逆操作 |
|---|---|
| 新建 | 软删除当前版本，写入新的回收站记录。 |
| 修改 | 恢复原可写字段并重新计算派生字段，保留当前身份、时间和新版本。 |
| 删除 | 匹配未过期的删除操作和墓碑版本，用原标识恢复，标记对应回收站记录已恢复。 |
| 移动 | 按原日期和原排序位置恢复，同时检查受影响的相邻项、路段和关联约束。 |

逆操作通过同一写入口在新组提交，追加关联，原组按结果显示 `reverted` 或 `partially_reverted`。每条返回 `op_id`、`outcome` 和可空的 `reason`。全部跳过时 `change_set` 为 null，省略 `X-Change-Set`。权限失败或数据库错误整笔拒绝。

回收站支持日程项、路段、预订项、账、页面和附件，保留 30 天。手动恢复同样通过引擎写新组并消费有效删除记录，已存在报 422 `already_exists`，已过期报 404。删除整本书走独立的双人同意与 7 天恢复流程。通用撤回不得绕过本人确认、双人同意或清理期限。

## 6. B1 要验证的边界

用 fake 验证跨书、换行动者、换连接、超时边界、重复键换正文、同值不同版本、只撤一部分及全部跳过。用 PostgreSQL 验证并发加入、同键并发、回收站二次恢复、确认与丢弃竞争、记录后写入失败时无残留。B3 加入第 31 处、第 5 次删除、同会话暂存可见性、整组冲突回滚和每组仅一次快照。

并发场景中，第 31 条触发确认后，未封组时请求确认必须失败。封组与第 32 条追加竞争时，若追加先拿到锁，用户看到的完整明细包含 32 条。若封组先拿到锁，已公布的 31 条保持不变，第 32 条只能进入新组。断言确认生效的操作标识序列与用户读取的封组明细完全相同。

身份模块另测开发登录和注销的首次请求、原凭据重试、只持有键的重试，以及失去旅书权限后的幂等请求。开书和入书须共用自动取名函数，测试账号名为 20 和 21 个码点、包含非 BMP 字符、截短后重名，以及重名不导致认领。
