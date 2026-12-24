# 运维：备份、巡检、预发、自动合并

这里的东西默认都不工作，填了下面的配置才开始。配置只写在 Coolify 和 GitHub 的密钥里，不进仓库。

## 每日备份

`docker-compose.coolify.yml` 里的 `backup` 服务每天导出数据库，和附件卷一起用 [restic](https://restic.readthedocs.io/) 加密后存到站外；每周把最近一份恢复到容器里的临时数据库，核对登记着的每个附件和照片原件都在、大小也对，并抽读 5% 的内容。保留 14 天、8 周、12 个月。容器每次启动也会先备份和演练一次。

在 Coolify 的环境变量里填：

| 变量 | 填什么 |
|---|---|
| `BACKUP_REPOSITORY` | S3 兼容存储，例如 `s3:https://<服务地址>/<桶名>/travelpaper`。桶要私有，最好和服务器不在同一家 |
| `BACKUP_PASSWORD` | 加密密码，自己生成（`openssl rand -hex 32`）。**另存一份在密码管理器里：丢了它，备份就打不开了** |
| `BACKUP_ACCESS_KEY`、`BACKUP_SECRET_KEY` | 只能读写这一个桶的密钥 |
| `BACKUP_REGION` | 服务要求时填 |

重新部署后看 `backup` 的日志，出现「备份完成」和「恢复演练通过」才算好。超过 26 小时没有成功的备份、4 天没能清理旧备份，或 9 天没有通过演练，这个容器会变成 unhealthy。

- 附件存在 S3（`ATTACHMENT_STORAGE=s3`）时，这里只备份数据库，附件桶要另外开版本或复制。
- 备份不停站：先导出数据库再读文件。这之间被永久清理掉的附件可能不在备份里，演练会报出来。
- 备份或清理做到一半被停掉（例如正好重新部署）会留下锁。锁半小时后过期，过期后会自己清掉；这期间清理或演练可能报失败，每小时会再试。确认没有别的备份在跑时，也可以马上运行 `restic unlock --remove-all`。
- 一个备份仓库只给一个站用，两个站共用会互相清理。
- 正式站上本来就丢了的文件，演练也会报出来。先从更早的备份里找回来。
- 会话密钥等环境变量不在备份里，要另外保存。

**有大的数据迁移之前**，先在 `backup` 容器里运行 `backup keep`，看到「备份完成」再部署。部署时自动的那次和迁移是同时开始的，不能当成迁移前的备份。`keep` 的那几份不会自动清理，不要了用 `restic forget <编号> --prune` 删。

**恢复。** 停掉 app，在一台装了 restic 的机器上用同样的变量取回：

```sh
restic restore latest --tag travelpaper --target ./restored
```

得到 `var/lib/backup/db.dump` 和 `data/`。之后按 [backend/README.md](../backend/README.md)「备份、恢复与演练」，恢复到新的空项目里，核对后再切换。

改了这里以后运行 `ops/backup/test.sh`（要 Docker）：真的备份、毁掉、恢复一遍。CI 也跑它。

## 巡检

`.github/workflows/watch.yml` 每半小时从外面看一次站点（`ops/smoke.py`：进程、数据库、首页、接口、登录入口）。连着三次都不对才算坏。每个站每次故障通知一次，没发出去的下次再试。GitHub 仓库的密钥：

| 密钥 | 填什么 |
|---|---|
| `PRODUCTION_URL`、`STAGING_URL` | 站点地址，没填的跳过 |
| `MULTICA_ALERT_URL` | Multica 自动任务的 webhook 地址，没填就只有 GitHub 的邮件 |

## 预发站

在 Coolify 用同一份 `docker-compose.coolify.yml` 再建一个资源，用另一个域名，跟 `main` 自动部署；正式站关掉自动部署，由人来升级。

- 数据库和附件卷是新建的，只放虚构的「示例之旅」，不复制正式库。
- `NANAKO_CLIENT_ID`、`NANAKO_CLIENT_SECRET` 另外登记一个应用。不为了测试放开开发登录。
- 备份的变量不填。
- 部署后运行 `SITE_URL=<预发地址> ops/smoke.py`。

## 退回上一版

在 Coolify 里部署上一个好的提交。**新版带数据迁移时，旧程序不一定认得新的表**：迁移先加后删，才能只退程序；否则要从迁移前的备份恢复，会丢掉那之后的改动，由所有者决定。

## 低风险自动合并

规则在 [协作方式](../docs/process.md)「风险分级」。仓库变量（Settings › Secrets and variables › Actions › Variables）：

| 变量 | 填什么 |
|---|---|
| `TEAM_LOGIN` | 小队开 PR 用的 GitHub 账号 |
| `REVIEWER_LOGIN` | 审查员给「通过」用的账号，必须和上面不同 |
| `AUTO_MERGE_LOW_RISK` | `true` 才工作。**要停就删掉它** |

单个 PR 不想自动合并，加 `hold` 标签。

打开之前要确认：小队的账号没有改工作流的权限（令牌不给 `workflow`），审查员和写代码的用不同厂商的模型。自动合并的提交不会触发 `main` 上的检查，出了问题靠巡检和下一个 PR 发现。

## 反馈与站点版本

首次部署 0020 前，在旧 `backup` 容器执行 `backup keep`，确认备份完成。先确保新的备份脚本已生效再开放反馈写入，避免旧脚本备走原文。每日、手动保留和停站导出均只保留 `tp_feedback*` 表结构。恢复后反馈、截图、事件、队列、撤回编号、限额和幂等记录为空，灾难恢复时需人工核对在途任务与待重发反馈。新代码可以回退到旧应用，保留新表。已有反馈数据时迁移拒绝向下回退。

由所有者另行给 `docker-compose.coolify.yml` 的 `app` 服务补以下行。可选，留空时登录用户仍能提交、查看自己的反馈，缺少哪项就关闭该项对应的入口。

```yaml
# services.app.environment
FEEDBACK_OWNER_USER_IDS: ${FEEDBACK_OWNER_USER_IDS:-}
FEEDBACK_READ_TOKEN_SHA256: ${FEEDBACK_READ_TOKEN_SHA256:-}
FEEDBACK_WRITE_TOKEN_SHA256: ${FEEDBACK_WRITE_TOKEN_SHA256:-}
```

```yaml
# services.app.build.args
SITE_COMMIT: ${SOURCE_COMMIT:-unknown}
```

- `FEEDBACK_OWNER_USER_IDS` 填站长各自登录后 `GET /api/v1/me` 返回的账号 `id`，小写 UUID v7，英文逗号分隔，不加空格。仅限网页。
- 两枚令牌独立生成，各用 `tpfb.` 加 32 个安全随机字节的无填充 base64url 编码。对完整令牌（含前缀，无换行）取 SHA-256，分别填 64 位小写十六进制摘要。无效配置或相同摘要会阻止启动。替换或清空并重启全部实例可轮换或撤销。原值仅分别保存在 feedback-reader 进程和每日处理的独立密钥环境中，不进站点、命令参数、日志或仓库。按[反馈设计](../docs/design/2026-12-24-feedback.md#防止被反馈里的话带偏)核验全部上线前提，再启用自动处理。
- `SOURCE_COMMIT` 必须在构建时取本次源码的 Git 提交号（40 位或前 12 位小写十六进制），不可用时传 `unknown`。构建后核对 `GET /api/v1/version` 的 `commit` 为同一提交前 12 位。网页从这个接口读取。没有提交号不能据此判断修复已上线。
