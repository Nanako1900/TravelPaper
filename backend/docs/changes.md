# 改动组设计（B0）

改动组是所有会改变旅书内容的写入边界。B0 只确定接口和持久化形状，业务实体在 B1 由各模块实现。

## 表结构草案

- `change_sets` 保存 `id`、`book_id`、行动者、`summary`、`status`、创建时间和可选的 `pre_snapshot_id`。状态取 `applied`、`held`、`reverted`、`partially_reverted`、`discarded`。
- `change_operations` 保存一组中的操作顺序、实体类型和标识、动作，以及 `before_json`、`after_json` 和 `reverted`。用 `(change_set_id, sequence)` 保证稳定顺序。
- 所有可改实体继续使用自己的整数 `version`。操作表保留完整前后值，撤回时不覆盖原记录。
- `tp_idempotency_keys` 是 B0 已建立的基础设施表，保存请求范围、幂等键、首次响应和 24 小时过期时间。

B0 的基础迁移不创建业务表。B1 会在同一事务边界内建立 `change_sets`、`change_operations` 和业务表的外键，并为 `book_id`、状态和创建时间建立查询索引。

## 核心接口草案

```text
Begin(ctx, actor, bookID, summary, options) -> ChangeSetHandle
ChangeSetHandle.Record(entity, entityID, action, before, after, fields)
ChangeSetHandle.Apply(ctx) -> Result{change_set, changed_entities}
ChangeSetHandle.Hold(ctx) -> Result{change_set(status=held)}
Revert(ctx, changeSetID, optional opIDs) -> Result{new change set, skipped operations}
Confirm(ctx, changeSetID) -> Result{applied change set}
Discard(ctx, changeSetID) -> Result{discarded change set}
```

`Begin` 在同一数据库事务中锁定书的写入上下文。每次 `Record` 都先检查实体当前 `version`，写入时将版本加一，并把前后值写入操作表。网页一次保存自动创建一组，MCP 会话复用同一组，响应通过 `X-Change-Set` 返回标识。所有入口都只能调用这些核心方法，仓储层不暴露绕过记录的更新函数。

`Revert` 读取原操作的 `after` 与实体当前版本。当前版本已经被后续改动改变时跳过该操作并返回原因，未冲突的逆操作作为新的改动组追加。`Confirm` 重新做版本检查后逐条生效，任何冲突都返回 `version_conflict`，不做部分提交。`Discard` 只允许本人丢弃仍为 `held` 的组。

## 与快照的关系

快照模块提供 `SnapshotStore` 接口。MCP 改动组第一次写入前调用 `SnapshotStore.Create(kind=auto_ai, changeSetID=...)`，每天第一次写入前创建 `auto_daily`，整版恢复和导入前创建对应自动快照。快照只保存整本旅书的 JSON 和附件引用，不在改动组事务中复制附件内容。B1 的 `Begin` 接收可选的 `BeforeWrite` 钩子，B3 接入快照实现后即可在不改变业务模块的情况下启用自动快照。
