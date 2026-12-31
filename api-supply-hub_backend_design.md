# api-supply-hub 后端设计（new-api 二次开发）

> 状态：设计稿 v0.1（待确认）
> 需求文档：[`api-supply-hub_requiremnt.md`](./api-supply-hub_requiremnt.md)
> 参照实现：`/Users/wei.shi/Documents/code/api-supply-hub`（Rust + PostgreSQL 18）
> 代码基线：`new-api-ikunycj`（Go / Gin / GORM v2，需同时兼容 SQLite / MySQL / PostgreSQL）

## 1. 目标与边界

在 new-api 内新增独立的「供货 / 账本」后端模块，实现需求第一期：

1. 上游 new-api 连接管理（凭证加密、连通性校验、`quota_per_unit` 缓存）。
2. 上游分组 / 模型 / 渠道清单同步（快照 + 差异）。
3. 渠道绑定与生命周期（在上游建渠道、绑定已有渠道、启停、解绑/归档）。
4. 用量抄表与增量入账（按上游渠道 `used_quota` 增量换算微美元，含骤降 / 消失 / 单位变化 / 首次出现保护）。
5. 基础账本查询（渠道 / 上游 / 供应商 / 日维度汇总）。
6. 供应商标记（复用 `users`，独立关联表）与审计日志。

不做的部分（沿用需求文档）：

- 不改 relay、不改 `channels.used_quota`、`users.quota`、`logs` 的写入逻辑；账本表不回写业务表。
- 不做二期内容：价格与结算审批、付款、链上核对、供应商门户、号池收号（「密钥审核」tab 的语义属于二期）。
- 上游「本实例作为上游被下游接入」直接复用现有管理 API，不新增协议，只在文档/页面给出接入说明。

## 2. 模块划分与目录结构

沿用现有分层（Router → Controller → Service → Model），新增文件全部带 `supply` 标识，不修改既有业务逻辑；仅在既有文件里做「挂载点」级改动。

```
model/
  supply_upstream.go          // supply_upstreams、supply_upstream_groups/models/channels
  supply_binding.go           // supply_bindings
  supply_usage.go             // supply_usage_readings/deltas/daily/hourly、supply_usage_issues
  supply_supplier.go          // supply_supplier_profiles、supply_price_plans（预留）
  supply_sync.go              // supply_sync_jobs、supply_locks
  supply_audit.go             // supply_audit_logs
  main.go                     // 【改动】migrateDB / migrateDBFast 的 AutoMigrate 列表追加上述模型
  system_task.go              // 【改动】新增 SystemTaskTypeSupplySync = "supply_sync"

service/supply/
  crypto.go                   // AES-256-GCM 加解密（上游令牌/账密）
  settings.go                 // supply 配置项（注册到 config.GlobalConfig 的 supply_setting）
  client.go                   // 上游 new-api 管理 API 客户端
  client_types.go             // 上游返回结构、错误分类
  catalog.go                  // 分组/模型/渠道快照同步
  binding.go                  // 建渠道、绑定、启停、解绑、归档
  meter.go                    // 抄表、增量换算、异常识别、汇总
  anomaly.go                  // 异常列表与人工确认/重置/封账
  query.go                    // 账本汇总查询
  sync_run.go                 // 单上游一轮同步编排（锁、job、状态更新）
  models.go                   // 上层可用的轻量 DTO（如需，也可放 dto/supply.go）

controller/
  supply_upstream.go
  supply_binding.go
  supply_usage.go
  supply_supplier.go
  supply_settings.go
  system_task_handlers.go     // 【改动】RegisterScheduledSystemTasks 注册 supplySyncHandler

router/
  supply-router.go            // 新文件：registerSupplyRoutes(apiRouter)
  api-router.go               // 【改动】调用 registerSupplyRoutes(apiRouter)
```

命名约定：模型文件、导出函数统一 `Supply` 前缀或放在 `service/supply` 包内；表名统一由 `TableName()` 返回 `supply_*`。

## 3. 数据模型

所有表遵循 `AGENTS.md`：

- 主键 `int64` 自增（`gorm:"primaryKey"`），时间字段用 `int64` Unix 秒（`created_at` / `updated_at` / 各类 `*_at`），不用数据库 `DATETIME` 默认值。
- 金额用 `int64` 微美元（1 USD = 1,000,000 micro），用量用 `int64` quota 单位；禁止 `float64` 进账本。
- 保留字列规避：上游渠道的 `group` 落库为 `group_name`；不使用 `key` 作列名（用 `token_enc` 等）。
- 布尔语义用 `int`（0/1）或 `varchar` 状态枚举，不用 `gorm:"default:true"`。
- JSON/长文本用 `type:text`，编码一律走 `common.Marshal/Unmarshal/UnmarshalJsonStr`。
- 唯一索引显式命名（`uniqueIndex:uk_supply_xxx`），避免不同库自动命名差异。

### 3.1 `supply_upstreams` 上游连接

| 列 | 类型 | 说明 |
|---|---|---|
| `id` | int64 PK | |
| `name` | varchar(128) | 唯一（同一实例内） |
| `endpoint` | varchar(255) | 规范化后的 origin（去尾斜杠、无路径），如 `https://api.example.com` |
| `auth_type` | varchar(16) | `token` / `login`（一期先落 `token`，`login` 字段与分支预留） |
| `token_enc` | text | AES-GCM 密文（仅 token 模式） |
| `token_hint` | varchar(16) | 令牌尾号，用于界面展示 |
| `user_id_header` | int64 | 发送的 `New-Api-User` |
| `username_enc` / `password_enc` | text | 登录模式预留（仅当需要时启用） |
| `default_channel_setting` | text | 建渠道时的默认 `setting` JSON 模板（一期白名单：`proxy`、`force_format`、`thinking_to_content`、`pass_through_body_enabled`），可空 |
| `mode` | varchar(16) | `open` / `read_only` / `paused` / `closed` |
| `quota_per_unit` | int64 | 最近一次确认的换算基准（上游 `/api/status`） |
| `quota_per_unit_at` | int64 | 缓存时间 |
| `remote_user_id` / `remote_username` / `remote_role` | int64 / varchar / int | `/api/user/self` 校验结果 |
| `min_interval_seconds` | int | 该上游抄表最小间隔，0 表示用全局默认 |
| `last_sync_at` | int64 | 最近一次成功完成一轮同步的时间 |
| `last_sync_state` | varchar(16) | `ok` / `failed` / `partial` / `paused` |
| `last_error` | text | 最近错误摘要（脱敏） |
| `consecutive_failures` | int | 连续失败次数，用于状态标记与退避 |
| `remark` | varchar(255) | |
| `created_by` | int64 | |
| `created_at` / `updated_at` | int64 | |

索引：`uniqueIndex uk_supply_upstream_name (name)`。

### 3.2 快照表

`supply_upstream_groups`：`id`、`upstream_id`(index)、`group_name`、`description`、`synced_at`；唯一 `(upstream_id, group_name)`。

`supply_upstream_models`：`id`、`upstream_id`(index)、`model_name`、`source`（`channel` / `list`）、`synced_at`；唯一 `(upstream_id, model_name)`。

`supply_upstream_channels`：`id`、`upstream_id`(index)、`remote_id`、`name`、`type`、`status`、`models`(text，逗号分隔原样保存)、`group_name`、`used_quota`(int64)、`priority`(int64)、`weight`(int64)、`tag`、`remark`、`synced_at`；唯一 `uk_supply_upstream_channel (upstream_id, remote_id)`。

快照同步策略：一轮成功分页拉取后，在事务内 upsert 本次出现的渠道，并删除 `upstream_id` 下本次未出现的旧记录（「上游有、我们没有」用全量快照与绑定表对比即可）。拉取中途失败不回写部分快照。

### 3.3 `supply_bindings` 渠道绑定

| 列 | 类型 | 说明 |
|---|---|---|
| `id` | int64 PK | |
| `upstream_id` | int64 | 必填，索引 |
| `remote_id` | int64 | 上游渠道 id |
| `remote_name` | varchar(255) | 绑定/最近同步时的上游渠道名快照 |
| `local_channel_id` | int64 | 可空（0 表示仅账本登记，不关联本地 `channels`） |
| `supplier_user_id` | int64 | 可空（0），指向 `users.id`；一期允许只归属到上游 |
| `task_id` | int64 | 预留（二期供货任务） |
| `phase` | varchar(16) | `queued` / `sending` / `unknown` / `active` / `rejected` / `stopped` / `archived` |
| `read_issue` | varchar(24) | `` / `regress` / `absent` / `unit_change`（最近一次抄表异常，冗余字段便于筛选） |
| `baseline_set` | int | 0/1，是否已有基线（不能用 `last_raw_units=0` 判断） |
| `last_raw_units` | int64 | 水位线（原始 quota 累计值） |
| `last_per_unit` | int64 | 建立/更新水位线时使用的 `quota_per_unit` |
| `last_observed_at` | int64 | 最近一次成功观测时间 |
| `last_remote_status` | int | 上游渠道状态快照（1 启用 / 2 停用） |
| `tracked_from` | int64 | 开始抄表时间 |
| `tracked_until` | int64 | 停止抄表时间（封账/归档） |
| `archived_at` | int64 | 归档时间（归档后仍继续抄表，仅不允许启停） |
| `version` | int | 乐观锁版本号，每次水位线更新 +1 |
| `created_by` / `created_at` / `updated_at` | | |

索引：`uniqueIndex uk_supply_binding_remote (upstream_id, remote_id)`；`index` 于 `local_channel_id`、`supplier_user_id`、`phase`。

`phase` 语义：`active` 正常跟踪；`stopped` 已被人工停用；`archived` 归档（仍抄表）；`unknown` 建渠道后未能确认上游结果（需补查）；其余为二期任务流状态，一期不使用但枚举保留。

### 3.4 用量表

`supply_usage_readings`（观测快照，按需写）：

| 列 | 说明 |
|---|---|
| `id`、`upstream_id`、`binding_id`(index) | |
| `observed_at` | 观测时间（秒） |
| `raw_units` | 当前 `used_quota` |
| `per_unit` | 本次使用的 `quota_per_unit` |
| `delta_units` / `delta_micro` | 本次增量（异常时为 0） |
| `remote_status` | 上游渠道状态 |
| `issue` | `` / `regress` / `absent` / `unit_change` / `first_seen` |
| `job_id` | 所属同步任务 |

写入策略：仅在 `delta_units != 0` 或产生/变化了 `issue` 时写入，避免每 5 分钟对每个绑定写一行空读数（心跳只更新 `bindings.last_observed_at`）。索引 `(binding_id, observed_at)`。

`supply_usage_deltas`（增量流水）：

`id`、`upstream_id`、`binding_id`、`supplier_user_id`（入账时的归属快照）、`from_units`、`to_units`、`delta_units`、`per_unit`、`delta_micro`、`period_start`（上次观测时间）、`period_end`（本次观测时间）、`confirmed`(int 0/1)、`created_at`。
唯一：`uk_supply_delta (binding_id, to_units, period_end)`；索引 `(binding_id, period_end)`、`(upstream_id, period_end)`。

`supply_usage_daily`：`day`(varchar(10), UTC `YYYY-MM-DD`)、`binding_id`、`upstream_id`、`supplier_user_id`、`delta_units`、`delta_micro`、`readings`；唯一 `(day, binding_id)`，索引 `(day)`、`(upstream_id, day)`。
`supply_usage_hourly`：`hour`(varchar(13), UTC `YYYY-MM-DDTHH`)、其余同上；唯一 `(hour, binding_id)`。

时间桶用字符串（Go 侧由 `time.Unix(ts,0).UTC()` 计算），不依赖各数据库的日期函数与时区设置。

`supply_usage_issues`（异常/待确认项）：

`id`、`upstream_id`、`binding_id`（0 表示上游级，如 `unit_change`）、`kind`（`regress` / `absent` / `unit_change` / `unbound`）、`state`（`open` / `confirmed` / `reset` / `closed`）、`detail`（text）、`prev_units`、`cur_units`、`prev_per_unit`、`cur_per_unit`、`note`、`resolved_by`、`resolved_at`、`created_at`、`updated_at`。
索引：`(state)`、`(upstream_id, state)`、`(binding_id, state)`。
同一 `(binding_id, kind)`（单位变更为 `upstream_id, kind`）同时只保留一条 `open`，避免每次同步重复建单。

### 3.5 其他表

`supply_supplier_profiles`：`id`、`user_id`(unique)、`enabled`(int)、`remark`、`created_by`、`created_at`、`updated_at`。不改 `users` 表。

`supply_price_plans`（二期预留，一期建表不写接口）：`id`、`scope_type`（`upstream` / `supplier` / `binding`）、`scope_id`、`method`、`value`(int64)、`currency`、`effective_from`、`actor_id`、`created_at`。

`supply_audit_logs`：`id`、`actor_id`、`action`（如 `upstream.create`、`binding.provision`、`binding.switch`、`issue.confirm`、`settings.update`）、`target_type`、`target_id`、`detail`(text JSON)、`ip`、`created_at`；索引 `(created_at)`、`(target_type, target_id)`。

`supply_sync_jobs`：`id`、`upstream_id`(index)、`kind`（`all` / `catalog` / `usage`）、`trigger`（`schedule` / `manual`）、`state`（`pending` / `running` / `succeeded` / `failed`）、`started_at`、`finished_at`、`error`、`summary`(text JSON：渠道数、处理数、入账条数、新增异常数)、`created_at`；索引 `(upstream_id, state)`、`(created_at)`。

`supply_locks`：`lock_key`(varchar(96) PK)、`holder`(varchar(128))、`locked_until`(int64)、`updated_at`。锁键形如 `upstream-sync:<id>`。获取用 CAS：`UPDATE supply_locks SET holder=?, locked_until=? WHERE lock_key=? AND locked_until < ?`，`RowsAffected==1` 即成功；不存在先 `Create` 并忽略唯一冲突；释放用 `UPDATE ... SET locked_until=0 WHERE lock_key=? AND holder=?`。此方案 SQLite / MySQL / PG 通用。

### 3.6 迁移接入

`model/main.go`：

- `migrateDB()` 的 `DB.AutoMigrate(...)` 追加：`&SupplyUpstream{}`、`&SupplyUpstreamGroup{}`、`&SupplyUpstreamModel{}`、`&SupplyUpstreamChannel{}`、`&SupplyBinding{}`、`&SupplyUsageReading{}`、`&SupplyUsageDelta{}`、`&SupplyUsageDaily{}`、`&SupplyUsageHourly{}`、`&SupplyUsageIssue{}`、`&SupplySupplierProfile{}`、`&SupplyPricePlan{}`、`&SupplyAuditLog{}`、`&SupplySyncJob{}`、`&SupplyLock{}`。
- `migrateDBFast()` 的 `migrations` 列表同步追加（并行迁移；各表无外键约束，避免 SQLite `ALTER` 限制）。
- 不使用数据库外键约束（跨库与 SQLite `AutoMigrate` 行为不一致），引用完整性在 service 层校验。
- 新表均为新建，无需 `ALTER COLUMN` 类迁移；SQLite 上 GORM `AutoMigrate` 仅建表即可通过。

## 4. 上游客户端与安全

### 4.1 加解密（`service/supply/crypto.go`）

- 算法：AES-256-GCM，随机 12 字节 nonce；密文格式 `v1:` + base64(nonce || ciphertext || tag)。
- 密钥来源优先级（直接读环境变量，不依赖 `common.CryptoSecret` 变量，因为未设置 `SESSION_SECRET` 时它在每次启动时随机生成，会导致重启后无法解密）：
  1. `SUPPLY_ENCRYPTION_KEY`（32 字节，hex 或 base64 均可）。
  2. `CRYPTO_SECRET`（HKDF-SHA256 派生，salt `new-api-supply`，info `credential-v1`）。
  3. `SESSION_SECRET`（同上派生）。
- 启动时检查：若上游存在 `*_enc` 数据但上述环境变量均未设置，打印明确错误日志；保存凭证/解密时返回可读错误「请设置 SUPPLY_ENCRYPTION_KEY 或 CRYPTO_SECRET」。
- 任何接口、日志、错误摘要均不返回明文；列表/详情只返回 `token_hint`（末 4 位）。密文不参与 JSON 输出（`json:"-"`）。

### 4.2 HTTP 客户端（`service/supply/client.go`）

- 独立 `*http.Client`（不复用 relay 的 SSRF 客户端：上游由管理员配置，允许内网/自建实例）：超时取 `supply_setting.request_timeout_seconds`（默认 15s），最多跟随同 host 重定向 2 次。
- 端点规范校验：必须是 `http(s)` scheme、无 userinfo、无 query/fragment；`http` 与内网/回环地址仅当 `supply_setting.allow_private_upstream=true`（或环境变量 `SUPPLY_ALLOW_PRIVATE_UPSTREAM=true`）时允许，用于本地联调。
- 请求头：`Authorization: Bearer <token>`、`New-Api-User: <id>`、`Accept: application/json`、`User-Agent: new-api-supply/<version>`。
- 统一响应解析 `{success, message, data}`；错误分类：
  - `ErrUpstreamAuth`（401/403 或 success=false 且 message 提示鉴权/权限）
  - `ErrUpstreamNotFound`（404）
  - `ErrUpstreamRateLimited`（429）
  - `ErrUpstreamNetwork`（连接/超时/TLS）
  - `ErrUpstreamServer`（5xx）
  - `ErrUpstreamUnsupported`（接口不存在，如 405/HTML 响应，用于判断对端不是兼容 new-api）
- 每次调用带 `context.Context`，尊重任务取消；同一上游两次请求之间按 `min_request_interval_ms`（默认 100ms）节流。
- 错误信息脱敏：不记录 token、Authorization 头、密码；URL 仅保留 path。

方法集（对应需求 6.1）：

| 方法 | 上游接口 | 说明 |
|---|---|---|
| `Self(ctx)` | `GET /api/user/self` | 取 `id/username/role/status`，要求 `role >= 管理员(10)` 且启用 |
| `Status(ctx)` | `GET /api/status` | 取 `quota_per_unit`，要求为**正整数**；非整数、≤0、缺失或超过安全整数范围时报明确错误（见 4.3） |
| `UserGroups(ctx)` | `GET /api/user/self/groups` | 首选；失败回退 `GET /api/group/`（仅名称） |
| `ModelsEnabled(ctx)` | `GET /api/channel/models_enabled` | 取 `data[]` 字符串数组；失败回退 `/api/channel/models`（取 `data[].id`） |
| `SearchChannels(ctx, page, pageSize, keyword)` | `GET /api/channel/search?p=&page_size=&keyword=` | `page_size=100`，返回 `data.items`、`data.total` |
| `GetChannel(ctx, id)` | `GET /api/channel/:id` | 建渠道/启停后的回读校验 |
| `CreateChannel(ctx, req)` | `POST /api/channel/` | `{"mode":"single","channel":{...}}` |
| `SetChannelStatus(ctx, id, status)` | `POST /api/channel/:id/status` | 主路径；遇 405/400/404 回退 `PUT /api/channel/ {"id","status"}` |

建渠道请求体与参照实现一致：

```json
{
  "mode": "single",
  "channel": {
    "name": "supply-<upstream>-<seq>",
    "type": 1,
    "key": "<上游供应商提供的 key>",
    "models": "gpt-4o,claude-3-5-sonnet",
    "group": "default,vip",
    "status": 1,
    "auto_ban": 1,
    "base_url": "",
    "priority": 0,
    "weight": 0,
    "setting": "{\"proxy\":\"...\"}"
  }
}
```

注意：本仓库 `AddChannel` 成功时只返回 `{success:true}`（无渠道 id），因此创建后需通过 `GET /api/channel/search?keyword=<name>&p=1&page_size=20` 按 `name` + 创建时间窗口匹配唯一渠道，拿到 `remote_id` 后 `GET /api/channel/:id` 回读确认；仍无法唯一确定则绑定记 `phase=unknown`，供人工补查。启停同样回读 `status` 确认。

### 4.3 `quota_per_unit` 非整数 / 异常值的处理与提示

**何时会出现**：上游 `/api/status` 的 `quota_per_unit` 来自对端 `common.QuotaPerUnit`。对端默认 `500000`（整数），但在「系统设置 → 配额与计费」会把 `QuotaPerUnit` 作为浮点数字符串保存并解析（`model/option.go` 中 `strconv.ParseFloat`），因此以下情况会出现非整数或异常：

- 运维把配额单位设成小数（如 `1000.5`、`0.5`）；
- 误填为 `0`、负数或非数字字符串（对端解析失败会保留旧值或为 0，但接口仍会返回当前内存值）；
- 上游版本较旧/协议不兼容，`/api/status` 无此字段。

**判定与处理**：

- 解析 `quota_per_unit` 时用 `json.Number`，要求能无损转为正整数 `int64`（`1 <= v <= 1e12`，上限防止 `delta_units * 1e6` 溢出）；否则视为 `ErrUpstreamUnitInvalid`。
- 保存上游（新建、修改端点/令牌、`test`）时金额无法计算，**直接返回错误、不保存**：「上游 `quota_per_unit` 非正整数（当前值: xxx），无法换算金额，请先在上游系统设置中改为正整数后重试」。
- 已保存的上游在定时同步中检测到变为非整数/≤0：与「单位变化」走同一路径，但异常 `detail` 区分 `reason: invalid_value`（原值/新值/原始字符串），本轮暂停该上游所有绑定入账；同时把 `upstreams.last_sync_state=failed`、`last_error` 写明原因。
- 首次接入时若上游就是非整数：`POST /api/supply/upstreams` 直接拒绝，错误信息带上上游返回的原始值，前端展示在表单下方。

**如何告知用户**（前端已有 `端点（站点信息）`、`账单`、`密钥审核` 三个 tab）：

1. 保存/测试上游时：表单错误直接显示上面的错误文案；`test` 返回的 `quota_per_unit_raw` 原样显示（如 `1000.5`）。
2. 定时同步发现异常：在 `supply_usage_issues` 建一条 `kind=unit_change`、`state=open` 的上游级异常，`detail` 含 `reason`、`prev_per_unit`、`cur_per_unit`；`端点` tab 的上游行显示「异常」标记与异常数量；`账单` tab 顶部展示待确认异常横幅；一期没有站内通知/邮件，如需可后续复用 `recordManageAudit` 进管理日志。
3. 异常确认弹窗中展示原因和原值，并给出处理建议：「请在上游系统设置中把 `QuotaPerUnit` 改为正整数，然后回到这里点『确认』采用新值」；`close` 会把上游置 `paused`。
4. 防止误导：`delta_micro = 0` 的极小增量不算异常，只在读数中体现，不弹提示。

### 4.4 建渠道时 `setting.proxy` 及其他 `setting` 的透传

参照实现在 `POST /api/channel/` 的 `channel.setting` 里传 `{"proxy": "..."}`（JSON 字符串）。本仓库 `dto.ChannelSettings` 支持的顶层字段：`proxy`、`force_format`、`thinking_to_content`、`pass_through_body_enabled`、`system_prompt`、`system_prompt_override`。方案：

- **三层来源，后者覆盖前者**：
  1. `upstreams.default_channel_setting`：上游级默认模板（建渠道弹窗里「默认渠道设置」可编辑，白名单字段为上表前 4 项）。适合该上游所有渠道固定走同一个代理出口的场景。
  2. `POST /api/supply/bindings/provision` 请求体里的 `channel_setting` 对象（同一白名单）：本次建渠道覆盖。
  3. 不传则只写 `{}`，由上游 new-api 按自身默认处理。
- **白名单校验**：服务端只接受 `proxy`、`force_format`、`thinking_to_content`、`pass_through_body_enabled` 四个键（避免把 `system_prompt` 等业务字段或未知键误传）；`proxy` 必须为空或为 `http`/`https`/`socks5`/`socks5h` URL（复用 `service.NewProxyHttpClient` 的 scheme 校验规则），非空时检查 `url.User` 是否可能泄露密码到日志——`setting` 落在上游，不回显到本实例日志和列表，仅在 `provision` 请求内一次使用。
- **序列化**：用 `common.Marshal` 生成 JSON 字符串后放进 `channel.setting`；合并顺序为默认模板 → 本次覆盖；若最终为空对象则不传 `setting` 字段。
- **安全**：`setting.proxy` 里的认证信息（如 `http://user:pass@proxy`）在本实例中不落库、不写审计的 `detail`（审计仅记是否设置了 `proxy` 与代理 scheme/host，不含 userinfo）。
- **后续扩展**：如果需要在绑定上记住已设置的 `proxy`，在 `supply_bindings` 加 `channel_setting_snapshot`（text，脱敏后）即可；一期不做回读比对。

在 `supply_bindings/provision` 接口中增加字段：`channel_setting`（object，可空）。

## 5. 配置项（`supply_setting`）

沿用 `setting/operation_setting` 的注册模式：在 `service/supply/settings.go` 定义 `SupplySetting`，`init()` 中 `config.GlobalConfig.Register("supply_setting", &supplySetting)`，通过 `options` 表持久化 `supply_setting.<json key>`。

| 字段 | 默认 | 说明 |
|---|---|---|
| `sync_enabled` | true | 是否运行定时同步任务 |
| `sync_interval_seconds` | 300 | 每上游约定同步周期（最小 30） |
| `tick_interval_seconds` | 60 | 系统任务调度检查间隔 |
| `min_request_interval_ms` | 100 | 对同一上游两次 HTTP 请求的间隔 |
| `request_timeout_seconds` | 15 | 单次请求超时 |
| `page_size` | 100 | 渠道搜索分页大小（上限 100） |
| `allow_private_upstream` | false | 是否允许 `http://` 内网/回环端点（本地联调可开，环境变量 `SUPPLY_ALLOW_PRIVATE_UPSTREAM` 可覆盖） |
| `max_consecutive_failures` | 5 | 连续失败达到该值后页面高亮告警（不自动改 `mode`） |

已确认：`sync_enabled=true`、`tick_interval_seconds=60`（第一期固定为默认每 60 秒检查一次）、每轮全量分页拉取 `channel/search`（`page_size=100`）。

读写接口：`GET /api/supply/settings`、`PUT /api/supply/settings`（写操作调用 `model.UpdateOption` 并写审计）。配置在 `config.GlobalConfig` 中为进程内缓存，多实例通过 `SyncOptions` 或重启加载（与现有 `monitor_setting` 行为一致）。

## 6. 调度与同步流程

### 6.1 复用系统任务框架

- 新增常量 `SystemTaskTypeSupplySync = "supply_sync"`（`model/system_task.go`）。
- `controller/system_task_handlers.go` 注册 `supplySyncHandler`，实现 `ScheduledSystemTaskHandler`：
  - `Type()` → `supply_sync`
  - `Enabled()` → `supply_setting.sync_enabled`
  - `Interval()` → `tick_interval_seconds`
  - `NewPayload()` → `nil`
  - `Run(ctx, task, runnerID)` → 调用 `service/supply.RunSyncTick(ctx, reporter)`，结束时 `finishSystemTaskHandler(..., succeeded/failed, summary, err)`。
- 这样多实例下由 `SystemTaskLock` 保证同一时刻只有一个节点执行；任务心跳由现有 `runWithLeaseHeartbeat` 续租，长同步不会丢锁。
- 启动挂载：`controller.RegisterScheduledSystemTasks()` 中增加 `service.RegisterSystemTaskHandler(supplySyncHandler{})`；`main.go` 已有调用不需要改。
- 定时任务行每分钟一条（仅在启用时），同步逻辑开头先做轻量查询：是否有到期上游或有 `pending` 的手动 job，没有则立即返回。

### 6.2 手动触发

`POST /api/supply/upstreams/:id/sync`（body: `{"kind":"all|catalog|usage"}`）：

1. 校验上游存在且 `mode` 为 `open` / `read_only`。
2. 写入一条 `supply_sync_jobs`（`trigger=manual`, `state=pending`, `kind`）。
3. 调用 `service.EnqueueSystemTask(model.SystemTaskTypeSupplySync, nil)` 唤醒 runner（若已有活动 `supply_sync` 任务则复用，不报错）。
4. 返回 `job_id`；前端轮询 `GET /api/supply/sync-jobs?upstream_id=` 查看进度。

同一上游同一时刻只允许一个同步（`supply_locks` 锁键 `upstream-sync:<id>`）。若锁被占用，pending job 保持 `pending`，下一个 tick 再试；超过 `lock_ttl`（默认 10 分钟）由 CAS 抢占。

### 6.3 单上游一轮同步（`sync_run.go`）

1. 抢锁 `upstream-sync:<id>`，失败则跳过本上游。
2. 汇总本轮要做的内容：`catalog` 是否有手动 `catalog/all` job；`usage` 是否有手动 `usage/all` job；无手动 job 且距上次同步 `< min_interval`（上游覆盖或全局 `sync_interval_seconds`）则跳过。
3. 拉取 `/api/status` 得 `quota_per_unit`：
   - 与 `upstreams.quota_per_unit` 不一致（且后者非 0）：不立即更新缓存；为该上游创建一条 `unit_change` 异常（`prev_per_unit`/`cur_per_unit`），本轮暂停用量入账，但仍更新清单快照。已有 `open` 异常不重复创建。
   - 一致或首次：继续。
4. 分页拉取 `/api/channel/search` 全量渠道（最多 `ceil(total/page_size)` 页，硬上限 200 页），得到本轮渠道清单 `items`。拉取中任一页失败：本轮记失败（`last_sync_state=failed`、`consecutive_failures++`、`last_error` 摘要），不写部分快照、不做抄表，结束。
5. **清单快照**：事务内 upsert `supply_upstream_channels`、删除本轮未出现的旧行。
6. **分组与模型**（`catalog/all` 时）：调用 `UserGroups`、`ModelsEnabled`，事务内替换快照表（Upsert + 删除消失项）；单个接口失败只记 warning 到 `last_error`，不阻断抄表。
7. **抄表**：加载该上游所有未封账的绑定（`tracked_until=0`，`phase IN (active, stopped, unknown, archived)`），按远程渠道索引处理，逐个 `meter.Apply`（见 6.4）。远端不存在或状态异常分别处理。
8. 更新上游状态：`last_sync_at`、`last_sync_state`、`last_error`、`consecutive_failures`（成功归零）。
9. 更新 job（manual job 置 `succeeded/failed`，写 `summary`）；释放锁。

### 6.4 抄表规则（`meter.go`）

输入：绑定 `b`、本轮远端渠道 `ch`（含 `used_quota`、`status`）或 `nil`（不存在）、当前 `per_unit`、观测时间 `now`。

每次处理在事务内：`lockForUpdate(tx)` 重读绑定（避免与人工确认并发），按 `b.version` 校验/递增，然后：

1. **远端渠道不存在**：
   - 绑定 `read_issue = absent`；若已有 open 的 `absent` 异常则不重复建；写一条 `issue=absent` 的读数（`raw_units=0`、`delta_* = 0`）。
   - 不入账、不改水位线。渠道恢复出现后，下一次正常按 `current - last_raw_units` 计算（包含消失期间的累计增量），并自动把 `absent` 异常置 `closed`（note：自动恢复）。
2. **首次（`baseline_set=0`）**：写基线 `baseline_set=1`、`last_raw_units=used_quota`、`last_per_unit=per_unit`、`last_observed_at=now`、`last_remote_status=status`、`tracked_from=now`；`read_issue=""`；写一条 `issue=first_seen` 的读数（`delta=0`）。不入账。
3. **单位变化防护**（兜底，正常已在 6.3.3 暂停）：若 `b.last_per_unit != 0 && b.last_per_unit != per_unit`：`read_issue=unit_change`，建/保持异常，不入账。
4. **回退/骤降**：`used_quota < b.last_raw_units`：
   - 不产生负增量；`read_issue=regress`；写 `issue=regress` 读数（`raw_units=used_quota`、`delta=0`）；不改水位线（直到人工确认）。
   - 建 open 的 `regress` 异常（`prev_units=b.last_raw_units`、`cur_units=used_quota`），已有则更新 `cur_units` 不改 `state`。
5. **无变化**：`used_quota == b.last_raw_units`：刷新 `last_observed_at`、`last_remote_status`；若此前 `read_issue=absent` 且渠道已恢复，关闭对应 `absent` 异常并清空 `read_issue`；无读数行。
6. **正常增长**：`delta_units = used_quota - b.last_raw_units`；`delta_micro = round(delta_units * 1_000_000 / per_unit)`：
   - 整数运算（一次四舍五入，half-up，避免乘法溢出）：
     `q = delta_units / per_unit; r = delta_units % per_unit; delta_micro = q*1_000_000 + (r*1_000_000 + per_unit/2) / per_unit`。
   - 插入 `supply_usage_deltas`（唯一键兜底幂等）；写 `issue=""` 读数；
   - 更新绑定水位线 `last_raw_units=used_quota`、`last_observed_at=now`、`last_remote_status=status`、`read_issue=""`、`version+1`；
   - 同事务 upsert `supply_usage_daily`（UTC 日）与 `supply_usage_hourly`（UTC 小时）：`delta_units +=`、`delta_micro +=`、`readings += 1`（唯一键不存在则插入，存在则 `gorm.Expr` 累加；单上游单写者）。
   - 若 `delta_micro == 0` 但 `delta_units > 0`：仍写 delta 行与读数（`delta_micro=0`），水位线推进；汇总 `delta_units` 累加，保证后续累计不丢精度。
7. **`phase=stopped` 的绑定**：仍观测并更新水位线与异常状态，但不新增增量入账（暂停计费）；恢复 `active` 时重设基线到当前值，不补算暂停期增量。归档 `archived` 绑定继续正常抄表入账（按需求「归档后仍继续抄表入账，只是不参与启停」）。
8. **状态**：`remote_status`（1/2）只记录，不自动改变 `phase`。

并发：人工确认通过 `anomaly.go` 在同一事务内 `lockForUpdate` 绑定并 `version+1`；抄表事务重读后以数据库当前值为准，`version` 不一致则本轮跳过该绑定，下一轮重新判定，不会重复计提。

### 6.5 异常确认（`anomaly.go`）

`POST /api/supply/usage/issues/:id/resolve`，body：`{"action":"confirm|reset|close","note":"..."}`。

| 异常类型 | `confirm` | `reset` | `close` |
|---|---|---|---|
| `regress` | 接受当前 `cur_units` 为新基线（`last_raw_units=cur_units`、`baseline_set=1`、`read_issue=""`），不补记差额；异常置 `confirmed` | 同 `confirm`，异常状态置 `reset` | 绑定置 `stopped`、`tracked_until=now`、`read_issue=""`；异常置 `closed` |
| `unit_change` | 采用新 `per_unit`：更新 `upstreams.quota_per_unit=cur_per_unit`，该上游所有绑定 `last_per_unit=cur_per_unit` 并保持现有 `last_raw_units`（不重算历史），异常置 `confirmed` | 同上，异常置 `reset` | 上游置 `paused`，异常置 `closed` |
| `absent` | 绑定置 `stopped`、`tracked_until=now`（确认封账）；异常置 `confirmed` | 同 `confirm`，异常置 `reset` | 同上，异常置 `closed` |

所有解决动作写 `supply_audit_logs`（`action=issue.<action>`）并清空/更新对应绑定的 `read_issue`。

## 7. 绑定生命周期（`binding.go`）

- **绑定已有渠道**：`POST /api/supply/bindings`：`{upstream_id, remote_id, local_channel_id?, supplier_user_id?}`。校验上游存在、`remote_id` 在快照中存在（若快照无则实时 `GetChannel` 校验并写入快照）、`(upstream_id, remote_id)` 未绑定、`local_channel_id` 若填写须存在于本实例 `channels`。创建时 `phase=active`、`baseline_set=0`（首次抄表建基线，不追溯历史）。
- **在上游建渠道并绑定**：`POST /api/supply/bindings/provision`：`{upstream_id, name, key, type?, models, group, priority?, weight?, channel_setting?, supplier_user_id?, local_channel_id?}`。仅 `mode=open` 允许；`type` 一期固定 `1`（OpenAI 兼容，请求体传其他值直接报错）；`channel_setting` 见 §4.4。调用 `CreateChannel`，按 4.2 回读解析 `remote_id`；成功写绑定；`key` 仅透传给上游，不落本实例库。若上游确认结果不明，写 `phase=unknown`，供人工补查（`POST /api/supply/bindings/:id/reconcile` 用名称补查）。
- **启停**：`POST /api/supply/bindings/:id/switch`：`{enabled: true|false}`；`archived` 拒绝；调用 `SetChannelStatus` 后回读校验 `status`；成功更新 `bindings.last_remote_status`（`phase` 不变）。上游无权限/不存在时错误透出并写审计。
- **解绑/归档**：`POST /api/supply/bindings/:id/archive`（`phase=archived`、`archived_at=now`，保留绑定与账本，仍抄表）、`POST /api/supply/bindings/:id/restore`（恢复 `active`）；不删除上游渠道，也不物理删除绑定（保留唯一键，避免同一上游渠道重复绑定产生双份账本）。
- **供应商归属**：`GET/POST/DELETE /api/supply/suppliers` 维护 `supply_supplier_profiles`（`user_id` 必须是已存在用户）；`POST /api/supply/bindings/:id/assign` 修改 `supplier_user_id`，历史增量行保留入账时快照，不改写。
- **模型缺口**：不落表，查询时计算：本实例已启用模型集合（`model.GetEnabledModels()`）对比上游（或指定上游）快照中的模型集合，输出「上游有、本地没有」清单与来源分组/渠道。

## 8. 接口设计（`/api/supply/*`）

路由：新建 `router/supply-router.go`，在 `apiRouter` 下建组：

```go
supplyRoute := apiRouter.Group("/supply")
supplyRoute.Use(middleware.AdminAuth())
```

权限：一期统一 `AdminAuth()`（管理员及以上）；写敏感操作（读/改上游凭证、人工确认）后续可接入 `service/authz` 新增 `supply` 资源（`supply:read` / `supply:write` / `supply:credential`）。供应商门户接口（二期）单独走 `UserAuth()` 并校验 `supply_supplier_profiles` 归属，不与本组混用。

统一响应：`common.ApiSuccess(c, data)` / `common.ApiError(c, err)` / `common.ApiErrorMsg(c, msg)`；分页返回 `common.GetPageQuery(c)` 填充的 `{items, total, page, page_size}`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/supply/upstreams` | 列表（仅 `token_hint`、状态、上次同步信息） |
| POST | `/api/supply/upstreams` | 新建：`name/endpoint/auth_type/token/user_id_header/min_interval_seconds/remark`；保存前调用 `Self` 与 `Status` 校验，失败不落库；成功写快照与审计 |
| GET | `/api/supply/upstreams/:id` | 详情（含 `remote_username`、`quota_per_unit`、状态、计数） |
| PUT | `/api/supply/upstreams/:id` | 修改：`token` 为空表示不变；修改端点/令牌后重新校验；可改 `mode`、`remark`、`min_interval_seconds` |
| DELETE | `/api/supply/upstreams/:id` | 仅当无未归档绑定时允许；有绑定返回错误提示先归档 |
| POST | `/api/supply/upstreams/:id/test` | 实时调用 `Self` + `Status`，不落库，返回连通性/账号/角色/`quota_per_unit` |
| POST | `/api/supply/upstreams/:id/sync` | 创建手动同步 job 并唤醒系统任务；返回 `{job_id}` |
| GET | `/api/supply/upstreams/:id/catalog` | 分组、模型、渠道快照；含 `unbound_count` 与绑定友好视图 |
| GET | `/api/supply/sync-jobs` | 同步任务列表（`upstream_id`、`p=1`、`page_size=20`） |
| GET | `/api/supply/bindings` | 绑定列表（筛选 `upstream_id/phase/supplier_user_id/keyword`，分页） |
| POST | `/api/supply/bindings` | 绑定已有上游渠道 |
| POST | `/api/supply/bindings/provision` | 在上游创建渠道并绑定 |
| POST | `/api/supply/bindings/:id/switch` | 启停（`{"enabled":bool}`） |
| POST | `/api/supply/bindings/:id/assign` | 修改供应商归属（`{"supplier_user_id":0}` 清空） |
| POST | `/api/supply/bindings/:id/archive` / `restore` | 归档 / 恢复 |
| POST | `/api/supply/bindings/:id/reconcile` | 对 `unknown` 绑定按名称补查 |
| GET | `/api/supply/usage/summary` | 汇总：`group_by=day\|upstream\|supplier\|binding`、`from`、`to`、过滤项；数据来自 `supply_usage_daily` |
| GET | `/api/supply/usage/deltas` | 增量流水（分页）；另有 `usage/readings` 读数（分页） |
| GET | `/api/supply/usage/issues` | 异常列表（默认 `state=open`；筛选上游/类型） |
| POST | `/api/supply/usage/issues/:id/resolve` | 人工确认：`{"action":"confirm\|reset\|close","note":""}` |
| GET/POST/DELETE | `/api/supply/suppliers` | 供应商标记（`GET` 返回 profile + 用户基础只读字段） |
| GET/PUT | `/api/supply/settings` | 读取/更新 `supply_setting` |
| GET | `/api/supply/model-gaps` | 模型缺口：`upstream_id` 可选；返回上游有而本地未启用的模型清单（含来源分组/渠道） |
| GET | `/api/supply/audit-logs` | 审计日志（分页，筛选 target/action） |

JSON 请求体统一用 `common.UnmarshalBodyReusable(c, &req)` 或 `common.DecodeJson`（遵循 `AGENTS.md`，不直接 `json.Unmarshal`）。参数校验集中在 controller 层，错误文案通过 `common.ApiErrorMsg`/i18n 返回。

### 8.1 前端 5 个 tab 与后端接口映射

| tab（前端 section id） | 一期后端接口 | 备注 |
|---|---|---|
| 密钥审核 `key-review` | 无（二期：供应商交号审核）；一期可展示未绑定/异常渠道（`GET /api/supply/usage/issues`、`bindings`） | 收号、审核归属二期 |
| 账单 `bills` | `GET /api/supply/usage/summary`、`usage/deltas`、`usage/issues` | 一期为用量账本，结算单二期 |
| 模型缺口 `model-gaps` | `GET /api/supply/model-gaps` | |
| 供应商管理 `suppliers` | `GET/POST/DELETE /api/supply/suppliers`、`bindings` | |
| 端点（站点信息）`endpoints` | `GET/POST/PUT/DELETE /api/supply/upstreams`、`test`、`sync`、`catalog` | 「站点」即上游连接 |

## 9. 事务、并发与幂等

- **单上游互斥**：`supply_locks` CAS 锁（键 `upstream-sync:<id>`），TTL 10 分钟；任务级另由 `SystemTaskLock` 保证全实例只有一个 `supply_sync` 执行者。
- **抄表事务**：每绑定一个事务；先 `lockForUpdate(tx)` 重读绑定；增量流水唯一键 `(binding_id, to_units, period_end)` 兜底重复；汇总 upsert 与流水同事务。
- **人工确认事务**：`lockForUpdate(tx)` 绑定 + 更新异常状态 + 水位线 + 审计同事务。
- **快照同步事务**：一个上游的渠道快照在同一事务内 upsert/删除；分组/模型各自事务。
- **幂等**：同一轮同步重复执行时，已推进的水位线使 `delta_units=0`，不产生重复增量；建渠道操作不做自动重试（防重复建渠道），失败后由人工 `reconcile` 处理。
- SQLite：`lockForUpdate` 在 SQLite 上退化为无操作（现有 helper 已处理），依赖 SQLite 写串行化；所有上游 HTTP 调用都在开事务之前完成，不在事务内做网络请求。

## 10. 错误处理与可观测性

- 上游错误摘要截断（≤512 字符）写入 `upstreams.last_error` 与 `sync_jobs.error`，脱敏（不含 token、Authorization、密码、URL 查询串）。
- 连续失败次数记录，页面（`端点`）展示；同步任务成功/失败留存 `supply_sync_jobs` 便于排查。
- 关键操作写 `supply_audit_logs`：上游增删改/token 轮换、手动同步、建渠道、绑定/解绑/归档/恢复、启停、供应商归属变更、异常解决、配置修改。控制器同时可调用现有 `recordManageAudit`（`logs` 表 `type=manage`）保持与管理审计一致。
- 每轮同步完成打印一行摘要日志（上游 id、渠道数、绑定数、入账条数、异常数、耗时）；正常同步不逐条打印。

## 11. 测试计划

- 测试库：`sqlite.Open(":memory:")`（参考 `model/task_cas_test.go`），断言用 `testify require/assert`（遵循 `AGENTS.md`）。
- `service/supply/meter_test.go`：首见建基线、正常增长（四舍五入边界、极小增量 `delta_micro=0`）、回退保护、无变化、渠道消失与恢复、单位变化保护、人工 confirm/reset/close、重复执行幂等、`stopped` 不计费、`archived` 继续计费。
- `service/supply/client_test.go`：`httptest.NewServer` 模拟上游（self/status/groups/models/channel search/get/create/status），覆盖分页、错误分类、建渠道后按名称回读解析 id、PUT 回退、鉴权失败、脱敏。
- `service/supply/crypto_test.go`：加解密往返、随机 nonce、篡改失败、无密钥报错、密钥来源优先级。
- `model/supply_*_test.go`：唯一约束冲突、锁 CAS、汇总 upsert 累加。
- `controller` 层：路由存在性与权限（`AdminAuth` 拒绝普通用户）轻量测试。
- 手工验收：SQLite + MySQL + PG 启动迁移无报错；用两个本地 new-api 实例互为上下游跑通「建渠道 → 启停 → 抄表 → 异常确认」。

## 12. 实施顺序（工作拆解）

1. **数据层**：15 个模型定义 + `TableName()` + 基础 CRUD/model 方法 + 两个迁移列表注册。
2. **配置与加密**：`supply_setting` 注册、`crypto.go`、环境变量校验。
3. **上游客户端**：`client.go` + 错误分类 + 模拟上游测试。
4. **目录同步**：分组/模型/渠道快照拉取与落库 + `catalog` 查询（含模型缺口）。
5. **抄表与入账**：`meter.go`、`anomaly.go`、日/小时汇总、`query.go`。
6. **绑定生命周期**：绑定/建渠道/启停/归档/恢复/补查、供应商 profiles。
7. **调度接入**：`supply_sync` 系统任务 handler、`RegisterScheduledSystemTasks` 注册、手动 job 唤醒。
8. **接口层**：`controller/supply_*.go`、`router/supply-router.go`、路由挂载。
9. **测试与验收**：补齐测试、三库迁移验证、前端联调字段契约。

（一期完成后再进入二期的价格/结算/供应商门户/号池等模块。）

## 13. 已确认的设计决策（2026-12-30）

1. **接入方式**：一期只做 Access Token；`login` 仅字段层面预留，不实现账号密码登录。
2. **加密密钥**：未配置加密密钥（`SUPPLY_ENCRYPTION_KEY` / `CRYPTO_SECRET` / `SESSION_SECRET`）时拒绝保存上游凭证。
3. **调度方式**：接入系统任务框架，`supply_sync` 默认每 60 秒检查一次。
4. **抄表请求量**：每轮全量分页拉取 `GET /api/channel/search`（每页 100 条）。
5. **`quota_per_unit` 非整数或 ≤0**：建 `unit_change` 异常并暂停入账；保存/测试时直接报错拒绝，提示方式见 §4.3。
6. **一期「密钥审核」tab**：先用未绑定/异常渠道占位。
7. **权限**：一期 `/api/supply/*` 统一使用 `middleware.AdminAuth()`，不新增 `service/authz` 资源。
8. **建渠道 `setting` 透传**：见 §4.4——上游默认模板 + 本次请求覆盖，白名单字段（`proxy` 等 4 项），`proxy` 校验 scheme，不落库不写日志。
