# 改动组的写入与撤回

依据 [API 契约](../../docs/contract/api.md)、[数据模型](../../docs/contract/data-model.md) 和 [PM 的裁定](https://github.com/Nanako1900/TravelPaper/issues/10#issuecomment-7868195024)。下面是各模块共同遵守的实现约定。B1 不运行 AI 服务。

## 1. 接入一种写操作

`internal/changes` 的引擎持有操作注册表。路由从认证入口取得 `core.Actor`，从路径、请求头、经校验的 JSON 分别构造作用域和命令。调用方不能在 JSON 中指定身份、改动组状态或新版本。

```go
type Command struct {
    Name    string       // 注册名，与网页 operationId 对应
    Target  string       // 实体标识，日期使用 YYYY-MM-DD
    Version *int64       // nil 表示没有 If-Match，0 是明确传入的版本
    Input   core.Data    // 仅可写字段，保留缺失与 null 的差别
    ObjectKey    string          // 只由服务端分配，上传的新文件标识
    ObjectChecks map[string]bool // 只在本次上传内使用，记录已检查过的文件
}
```

1. 在领域包中写一个接收 `*changes.Editor` 和 `changes.Command` 的处理函数。用 `Register` 将名字、权限策略、函数绑定。重名或没有处理函数时在启动期失败。一个名字只绑定一种操作。按实体注册对外投影，正常响应和版本冲突共用投影。
2. 例如 `patchMember` 的目标是路径上的同行人。先查本书当前记录，带原版本，检查名字长度、非空、重名，再构造编辑。`createItem` 同时建立关联预订时，每条记录各写一个操作，归到同一组。修改不得让客户端重写所属书、作者、版本或账户绑定。
3. 业务函数只能从编辑器取副本、提交新增、更新、删除、移动意图。编辑器保存第一份镜像，生成新版本、时间及作者，再让当前事务内的后续操作看到新结果。返回错误会放弃本次全部意图。数据库错误在产生处用 `diagnostic.At` 补固定模块和步骤名。不要把参数或正文放入步骤名。
4. 网页、MCP、导入和示例脚本调用同一引擎。业务表的 DML 只在 `internal/changes/internal/storage`。Go 的内层 `internal` 限制导入范围，业务处理函数拿不到 pgx 事务、连接池或可提交的存储接口。仓库边界测试核查依赖和写 SQL。`internal/store` 管连接池和迁移，身份基础设施只写账号、会话、登录状态和会话操作的重试凭据摘要。系统清理仅能清理过期数据。使用一个 `DATABASE_URL`，应用内的包边界无法阻止有数据库管理权限的人直接改库。

## 2. 一次请求如何落库

- 从有效的本地会话或已授权连接取得账号。以书和账号实际绑定的活动同行人覆盖外部传入的 `MemberID`。无登录返回 401，跨书、无效成员、无权看的私有对象与不存在同为 404。先检查可见性，再做版本和内容校验。普通读也经过这道门。只读入口使用单独的投影，不接受命令。
- 连接权限与本人权限取交集。不能写的连接返回 403，归档书拒绝普通修改，解归档单独放行。移除、删书、邀请、确认和丢弃等动作只允许网页本人，AI 得到 `human_only`。开书时在同一事务建立首位同行人。通过有效邀请入书时只允许执行加入动作，不能获得普通读写权限。
- 写事务按书串行。取得幂等锁和书锁后统一取时，再加载当前版本。过期判断、记录时间及幂等保存使用同一个时刻。读事务用一致快照。每次修改和删除都比较版本，包含认领、放弃、标记、移动等动作。漏传必需版本返回 400，不匹配返回 409 `version_conflict` 和调用者可见的 `details.current`。首次改一天用版本 0。首次写路段可省版本，覆盖已有路段时必传。邀请开关不影响书的版本。
- 网页保存默认生成一组，`summary` 为 SQL NULL。`X-Change-Set` 指向同书同账号、同一同行人、同入口和同一连接的已生效组时可以追加。拒绝越权追加和向已撤回、待确认、丢弃的组追加。每组最多 10000 条，单次写入超出时整体拒绝。响应头给出实际使用的组标识。
- 先写实体与组，再按序追加操作、撤回关系与回收记录，在同一事务写入成功响应对应的幂等记录，最后提交。任一步失败都回滚。正常写入提交后立即对所有有权查看的人可见。
- POST 的 `Idempotency-Key` 可选。将账号、入口、连接组成作用域，分别保存其摘要、键摘要、请求摘要。请求摘要覆盖操作、目标、书、版本、组标识及规范化输入。按作用域和键排队。24 小时内重试先重新核验权限，再返回原状态、正文和组标识。同键不同请求为 422 `idempotency_key_reused`。过期可复用，失败不占键。会话动作没有业务操作，也不保存可重放的 cookie。

### 身份和邀请的事务边界

开书先保留首位同行人的标识，显式填写的名字优先占用。接受邀请只从链接摘要解析旅书，在锁内重查邀请、绑定和可认领状态。重复接受返回当前身份，不另建组。认领和解除认领在公开动态中用 `claimed` 布尔值表示账号绑定变化，不写入账号标识。头像等公开字段照常记录。重试直接核对幂等记录中的同行人，包含不产生改动组的操作。退出后以新身份加入，旧身份的幂等响应不可取回。

删除和移除按已认领的有效账号计票。移除时目标不参与投票。成员离开时撤销该成员发起的待同意请求。批准移除已认领成员时同组关闭有效邀请。历史回放检查授权、当前归档状态和实体规则，无法通过撤回来替代审批或恢复邀请。

登录只向 Nanako 请求 `profile`。回跳路径可能含邀请，`tp_login_states` 中的路径和 PKCE 校验值使用标准库 AES-GCM 加密，密钥由站点的 `SESSION_SECRET` 和本次登录及浏览器摘要派生。状态十分钟失效，回调以单条删除语句领取，先消费再换码。会话只存摘要。书内名字保持独立，活动成员头像取读取时的账号资料。

### 行程的关联与位置

同一天用 `sort`、标识升序确定位置。新建日程有起始时刻时优先插在最后一个同刻项之后，否则在第一个更晚或无起点的日程前分配键。未指定时刻的排在最后。移动以目标日的前一项为准，未给前一项时排在第一位。若两键之间已无空位，按原顺序分配新键，每次换键都在同一组中记作移动。住宿跨日移动，按原晚数计算退房日期。

写入前在副本上计算新的相邻关系。先记录不再相邻的路段删除，再记录日程改动。按端点覆盖路段时，如果该版本曾属于同一端点的另一条路段，要用 `leg_id` 确认目标，或者按标识 PATCH。

创建需要预订的日程时，先建日程，再创建一条指向它的预订。预订的 `item_id` 是关联的唯一来源。删除日程先解除预订关联，保留预订内容。`TrackLink` 在写事务内汇总关联的实际变化。如果日程本身没有被修改，在同组记录一次日程更新，推进版本并记录 `booking_id` 的前后值。只选择这条派生更新无法撤回关联，须选预订操作。整组撤回按倒序恢复。只撤一条时，`Guard` 重新检查当前成员、已占用的关联、位置、容量和日期，不隐式删除别人的后续改动。

## 3. 持久化布局

[0001](../migrations/0001_infrastructure.up.sql) 提供幂等表，[0002](../migrations/0002_core.up.sql) 定义核心数据，[0003](../migrations/0003_session_replay.up.sql) 处理会话重试，[0004](../migrations/0004_replay_member.up.sql) 保存业务重试的原成员。旧记录读取时沿用原组作者，无组且缺失原成员时拒绝重试。时间为 UTC，业务日期用旅书当地日期。新标识为 UUID v7。JSONB 内的金额使用整数，读取时保留 JSON 数字精度。

| 表 | 列、键与约束 |
| --- | --- |
| `tp_entities` | 按 `kind text` 分区。主键 `book_id uuid, kind text, entity_key text`。`version bigint` 从 1 递增，`data jsonb` 只存对象，`created_at, updated_at timestamptz`，`updated_by_member_id uuid`，可空 `private_to uuid` 表示仅此账号可见，可空 `deleted_at timestamptz` 表示墓碑。 |
| `tp_books, tp_members, tp_days, tp_items, tp_legs, tp_bookings, tp_invites` | 以上表的分区。书键等于书标识，日期键为当地日期，其他一般用 UUID 文本。同行人通过 `_user_id` 绑定账号，按书限定有效绑定、姓名和加入次序。路段按书、日期和端点对唯一。邀请只保存随机版本与不可反查的查找摘要。带下划线的内部字段禁止出现在 API、字段变化或冲突投影。 |
| `tp_users, tp_sessions, tp_login_states` | 账号用 `id uuid`，`provider, subject, display_name, avatar_url text`，提供方和 subject 唯一。会话用 `token_hash bytea`、`user_id uuid`。登录状态用 `state_hash, browser_hash bytea` 和 `verifier, return_to text`。三表均有 `created_at timestamptz`，账号另有 `updated_at timestamptz`，会话和登录状态有 `expires_at timestamptz`。不存 Nanako 令牌。 |
| `tp_session_replays` | `scope_hash, key_hash` 联合主键，与 `request_hash, token_hash` 都是 32 字节的 `bytea`。`expires_at timestamptz` 限定 24 小时。开发登录的重试校验原会话是否仍有效，退出重试校验原会话摘要和防跨站请求头。 |
| `tp_change_sets` | `id, book_id, user_id, member_id uuid`，`via text` 取 web 或 mcp，可空 `ai_connection_id uuid, client_name text, summary text`，`status text`，`created_at, updated_at timestamptz`。可空的 `pending jsonb` 只在 held 或 discarded 时保留提议。按书、创建时间和标识倒序读。 |
| `tp_operations` | `id, change_set_id uuid`，`seq integer` 组内唯一，`kind, entity_key, action text`。`before_data, after_data jsonb` 包含完整行镜像及位置，`before_version, after_version bigint`，`fields jsonb` 为对外字段变化。新建前镜像为空、版本为 0。记录只追加。 |
| `tp_reversals` | `original_op_id uuid` 主键，`inverse_op_id uuid` 唯一，二者引用原操作和成功生效的逆操作。跳过时不插入。 |
| `tp_trash` | `id, book_id uuid`，`kind, entity_key text`，`deleted_version bigint`，`deleted_by_member_id uuid`，`deleted_at, expires_at timestamptz`。每次删除有独立标识，恢复或清理后移去对应记录。 |
| `tp_idempotency_keys` | 主键 `actor_scope, key_hash bytea`，`request_hash bytea`，`response_status smallint`，`response_body bytea` 、`change_set_id uuid` 和 `member_id uuid` 可空，`created_at, expires_at timestamptz`。三个摘要都是 32 字节。 |

## 4. 组状态、动态与待确认

`applied` 可追加和撤回。撤回部分后是 `partially_reverted`，其余仍可撤回。全部已撤回为 `reverted`。`held` 只能由本人的网页确认或丢弃。丢弃后为 `discarded`，不写业务实体。状态变更和实体写入在书锁内一起提交。重复确认或丢弃返回 `not_held`。

待确认组记录拟议的操作镜像、原版本和新建时预分配的标识，不写业务行。普通读取始终取已提交的实体。确认时按原顺序重做权限、版本和资源注册的 `Guard` 检查，用真正落库时的镜像和版本生成生效记录。目标被其他人改过则跳过该条，其余继续。确认响应的可选 `skipped` 列出跳过的操作和原因。部分生效时清空可能涉及未生效内容的摘要。全部跳过按 `discarded` 处理，仍返回同一个组标识。其他不可恢复错误导致本次事务回滚。B1 用测试直接构造待确认组，不决定 AI 的成组与阈值。

同一实体的前一项冲突时，后续依赖该项的操作全部跳过。即使另一个人保存后的版本号恰好等于后续操作预期的版本号，也不能覆盖该人的修改。

列表按 `created_at, id` 倒序，按权限过滤后再计数、取前 20 条，空组不出现，详情按序返回全部可见操作。对外 `entity_id` 在日期操作中为 null，另带 `date`。`fields` 只列有变化的公开字段，前后值保留数组、对象和 null。`title` 取用户输入，缺失时为 null。混合组按当前读者可见的操作推导撤回状态，筛选使用相同的状态。完全不可见的组在读取和追加时均返回 404。

## 5. 撤回与回收

按组内序号倒序处理，支持只选指定 `op_ids`。对同一实体先检查当前版本是否等于操作生效版本。已经变化的返回 `skipped / changed_since`，绝不覆盖别人的修改。连续撤回同组对同一实体的多次编辑时，在内存跟踪上一步回到的原版本，仅用于判断能否继续逆序执行。每次实际落库仍从数据库当前版本加一。没有成功操作时 `change_set` 为 null，也没有响应头。

| 原操作 | 逆操作 |
| --- | --- |
| `create` | 删除刚创建的实体。某天元数据首次编辑的逆操作清空元数据，保留新的递增版本。 |
| `update` | 恢复原数据，保留实体标识与创建时间，作者和更新时间取本次操作。 |
| `delete` | 校验墓碑版本和有效期，恢复原数据并移去这次删除记录。 |
| `move` | 前后镜像同时保留 `date` 与 `sort`。恢复原日和原排序键，不能只把日期改回。 |

每个成功的逆操作有自己的操作标识和前后镜像，放入一个新的已生效组。撤回这个新组可重做，原组和原操作仍保留。审批、邀请或身份变更不能借逆操作绕开权限。冲突时不产生虚假的成功记录。

回收站按删除时间倒序，只读有效记录。恢复使用本次删除的 `trash_id` 校验书、可见性、版本和 30 天期限，旧链接不能恢复下一次删除。到期清理移去墓碑和回收记录，删除整书则采用独立的 7 天期限。

## 6. 附件写入和文件寿命

1. 网页和 MCP 都从 `attachments.Service.Upload` 进入。先查当前权限，随后在事务外读取和处理文件。将内容、缩略图、各页预览封为一个对象，计算整个对象的摘要。摘要和业务元数据进入请求指纹，随机键与临时检查结果不进入。REST 以会话或 Bearer 带幂等键的重试在书锁内核对权限、原成员和指纹。归档后可重放原结果，新写入仍被拒绝。
2. `changes.Editor.CreateAttachment` 在当前书的记录、墓碑和待确认新建项中查同摘要的对象。尚未核验时返回 `NeedObject`，放弃本次事务。上传服务在锁外读取并逐字节核对旧对象。优先检查标识较新的候选，检查表达到 4 项便停止查找未检查的旧对象。找不到可用副本时，向 `tp_file_objects` 登记随机键为 `writing`，再写入私有存储。缺失或损坏的旧副本不复用，权限和其他存储错误直接上报。
3. 重进同一命令，重新核验权限、目标、容量与引用。事务只能采用此次已经写好或验证通过、同书同摘要的对象。新对象与业务记录或待确认的提议一同提交，状态变为 `ready`。并发上传、同键重试或事务失败留下的未采用对象由 `Finish` 回收。没有外部文件读写占用书锁。
4. 归档更新原附件的版本、目标、角色和可见范围。当前有权读目标的同行人能读新文件。动态和定稿归因还检查操作前后镜像以及当前所有权。原来的私人待整理对同行人不可见时，对比只计可见变化，不提供该操作的链接和 AI 归因。快照不保存文件字节。恢复时先恢复目标及文件，再应用主图选择，过期的文件无法通过快照复活。
5. 清理程序先清除到期墓碑，再用 `Sweep` 查找无引用文件和超过一小时的未完成上传。持书锁重查实体、墓碑与待确认新建引用后，提交 `deleting`，释放锁后才删文件。成功后删除登记，失败留下登记供下次重试。撤回、丢弃、删书都不能使仍有引用的文件提前消失。
