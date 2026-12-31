# new-api 供货与账本模块需求文档（api-supply-hub 能力落地）

> 状态：讨论稿 v0.1
> 代码基线：`new-api-ikunycj` 分支 `api-supply-hub`（当前与 `main` 无差异）
> 参照实现：`/Users/wei.shi/Documents/code/api-supply-hub`（Rust + PostgreSQL 18）

## 1. 背景与目标

`api-supply-hub` 是一套 API Key 供货运营后台：号池收号 → 分配到上游建渠道 → 定时抄取上游渠道用量 → 双边核算应收应付 → 审批付款与链上核对。它自己不转发 API 流量。

本次目标是在 new-api 的二次开发中实现其核心能力，重点是：

1. **和上下游的 new-api 联通**：本实例既能作为下游从上游 new-api 采购，也能作为上游向下游 new-api 供货，同时提供内部管理后台。
2. **账单同步**：按上游渠道累计 `used_quota` 增量抄表，换算为微美元入账，支撑后续结算。

结论性约束（已确认）：

| 决策项 | 结论 |
|---|---|
| 角色定位 | 全链路：既做供货方，也做采购方，并含内部管理后台 |
| 联通范围 | 渠道/分组/模型同步、用量/账单同步、结算/付款闭环；**不做**账号与权限打通 |
| 账单口径 | **上游渠道累计 `used_quota`**（按增量入账） |
| 改造边界 | **只做供货/账本模块**，不改动现有 relay 转发、用户计费、额度体系 |
| 上游接入方式 | **复用 new-api 管理 API**（`/api/channel/*`、`/api/group/`、`/api/user/self`、`/api/status` 等），Bearer Access Token + `New-Api-User` 请求头 |
| 供货方身份 | **复用 new-api 现有用户体系**，增加供货方角色/属性 |
| 账本边界 | **独立账本表**，只读 new-api 用量与渠道数据，不影响现有用户 `quota` 与计费 |
| 第一期范围 | 上游接入与渠道同步、用量抄表与入账 |

## 2. 术语与角色

| 术语 | 定义 |
|---|---|
| 本实例 | 本次二次开发的 new-api 服务 |
| 上游 new-api | 本实例采购货源的对端 new-api（可能是自建实例或第三方实例） |
| 下游 new-api | 向本实例采购货源的对端 new-api |
| 供应商 | 提供原始 API Key/凭据的人，复用本实例的 `users` 用户，标记为供应商角色 |
| 上游渠道 | 上游 new-api 中按 Key 建立的一条 `channels` 记录，带 `used_quota` 累计值 |
| 本地渠道 | 本实例 `channels` 中对应的渠道（可为空，仅账本侧登记） |
| 渠道绑定 | 本地渠道 / 供货任务 ↔ 上游渠道 `remote_id` 的映射关系 |
| 抄表 | 定时读取上游渠道 `used_quota` 累计值并按增量换算金额 |
| 微美元（micro） | 金额最小单位，`1 USD = 1,000,000 micro`，全部整数运算 |
| quota_per_unit | new-api `/api/status` 返回的换算基准，通常 500000 quota = 1 USD，可配置 |

角色关系：

- **采购方（下游模式）**：本实例登记上游 new-api，拉取/同步其分组、模型、渠道，把上游渠道的用量抄回来，核算「我方应付上游」。
- **供货方（上游模式）**：下游 new-api 通过本实例的管理 API 在本实例建渠道、启停；本实例按渠道 `used_quota` 记账，核算「下游应付我方」。
- **内部管理后台**：管理员在本实例内管理上游连接、渠道绑定、供应商、任务、账本与结算。

## 3. 范围与分期

### 3.1 第一期（本次实现）

1. 上游 new-api 接入配置与管理。
2. 分组 / 模型 / 渠道清单同步。
3. 渠道绑定与生命周期（创建、启停、解绑、归档）。
4. 用量抄表与增量入账（含异常保护）。
5. 基础账本查询（按渠道 / 上游 / 供应商 / 日期汇总）。

### 3.2 第二期（后续，不在本次范围）

1. 价格与双边账本：上游应收、供应商应付、利润核算、计划改价。
2. 结算审批与付款：申请/开单 → 审批核定 → 确认付款、付款冲正。
3. 供应商门户（复用用户登录后看到自己的渠道、用量、账单）。
4. 号池与供货任务：收号校验去重、任务队列、重试与异常隔离、CSV 导出。
5. 链上 USDT 收款核对、Telegram 通知、代理管理。

明确不做：改动 relay 转发链路、改动现有用户额度扣费逻辑、把供货账本并入 `quota` 体系。

## 4. 总体设计原则

1. **模块隔离**：新增独立 service/controller/model 文件与独立数据表，表名统一前缀（建议 `supply_`），不修改现有业务表语义；如需关联现有 `channels` / `users`，只用外键字段引用。
2. **账本独立**：用量抄表结果只写供货账本表，不回写 `channels.used_quota`、`users.quota`、`logs`。
3. **金额精确**：金额与用量使用整数微美元或 `decimal`，禁止浮点；换算统一走 `used_quota * 1_000_000 / quota_per_unit`（四舍五入一次，存整数）。
4. **可重入/幂等**：抄表与同步按水位线推进，重复执行不重复入账。
5. **多库兼容**：所有新表与查询需兼容 SQLite / MySQL / PostgreSQL（遵循 `AGENTS.md`，使用 GORM 与 `common.*` JSON 工具）。
6. **安全**：上游令牌加密存储，日志与界面脱敏；只有管理员/根用户可配置上游，供应商只能看自己的数据。
7. **可审计**：关键操作（绑定、解绑、改价、出入账、人工确认）写审计日志。

## 5. 功能需求

### 5.1 上游管理（采购方）

管理员可新增、编辑、启停、删除一个上游 new-api 连接：

- 基础信息：名称、网址（`endpoint`，支持 `https://域名` 与显式 `http://公网IP[:端口]`）、备注。
- 鉴权信息：
  - 方式 A：Access Token（`Authorization: Bearer <token>`）+ `New-Api-User` 用户 ID。
  - 方式 B：账号密码登录获取会话（沿用 new-api `/api/user/login`，遇到 2FA 提示明确报错并暂停该上游）。
  - 令牌加密落库（复用现有加密/配置密钥机制），页面仅显示尾号，可轮换。
- 连通性校验：保存时调用 `/api/user/self` 校验身份与角色（需管理员及以上），记录账号 ID、用户名、角色。
- 单位与口径：读取 `/api/status` 的 `quota_per_unit` 并缓存，变更时给出告警并要求确认。
- 连接状态：`open`（可同步/可建渠道）、`read_only`（仅同步）、`paused`、`closed`；异常自动标记并告警（限流、鉴权失败、网络不可达）。
- 同步节流：最小请求间隔、并发上限、失败退避，避免对上游造成压力。

### 5.2 分组 / 模型 / 渠道清单同步

- **分组同步**：调用 `/api/group/`（及 `/api/user/self/groups`）拉取上游分组清单与说明，落库并显示差异。
- **模型同步**：调用 `/api/channel/models`（或渠道 `models` 字段汇总）拉取可用模型清单。
- **渠道清单同步**：分页调用 `/api/channel/search?p=&page_size=100`，获取上游渠道的 `id/name/type/status/models/group/used_quota/priority/weight/tag/remark` 等字段。
- 同步结果保存快照与同步状态：最近同步时间、成功/失败、错误摘要、上游渠道总数、本地未绑定的上游渠道（"上游有、我们没有"）数量。
- 支持手动触发同步与定时同步。

### 5.3 渠道绑定与生命周期

一期需要建立「本地对象 ↔ 上游渠道」的映射，作为抄表与账本归属的基础：

- **建渠道**：管理端选择上游、分组、模型、优先级/权重/限次，提交到上游 `POST /api/channel/` 创建渠道（一 Key 一渠道，`type=1`，支持 `setting.proxy`）。
- **绑定已有渠道**：手工或按命名规则（前缀/日期/后缀）匹配上游渠道，记录 `remote_id` 与上游名称快照。
- **启停**：`PUT /api/channel/` 或 `POST /api/channel/:id/status` 设置 `status=1/2`，并回读确认。
- **解绑/归档**：仅本地标记，不删除上游渠道；归档后仍继续抄表入账，只是不参与启停。
- **归属**：每条绑定记录归属某个供货任务 / 供应商（复用 `users`，通过独立关联表标记供应商角色与分成配置）；一期允许先只归属到上游。
- **防重复**：按上游渠道 `remote_id` 唯一约束，同一上游同一渠道不可重复绑定。

### 5.4 用量抄表与入账（核心）

- **数据源**：上游渠道的 `used_quota` 累计值（以及 `status`、`name`、`group`、`models` 等用于核对）。
- **抄表周期**：可配置，默认 5 分钟；支持按上游设置最小间隔。
- **增量算法**：
  - 维护每个绑定渠道的 `last_raw_units`、`observed_at`、`per_unit`、`amount_micro`。
  - 单次增量：`delta_units = current_used_quota - last_raw_units`；`delta_micro = round(delta_units * 1_000_000 / per_unit)`。
  - 平台侧金额只在增量 > 0 时累加，写「用量流水」与日/小时汇总。
- **异常保护**（参照 supply-hub 语义）：
  - **骤降/回退**（`current < last`）：不产生负入账，标记 `unconfirmed`，保留原始读数，等待人工确认；若确认为上游重置，则建立新基线。
  - **渠道消失**（上游清单里找不到）：标记 `absent`，暂停该渠道自动入账，待恢复或确认封账。
  - **单位变化**（`quota_per_unit` 变化）：暂停并告警，确认后按新单位重新建立基线，不重算历史。
  - **新渠道**：首次抄到只记录基线，不把历史累计一次性入账。
  - **重复/并发**：同一上游同一时刻只允许一个同步任务（分布式锁/任务表 CAS），避免重复计提。
- **落库**：
  - 读数快照：渠道、原始 units、per_unit、金额 micro、状态、观察时间。
  - 增量流水：渠道、起止 raw、delta micro、对应周期、是否已确认。
  - 汇总：按小时 / 按日。
- **人工确认**：管理端可查看异常列表（骤降、消失、单位变更、未绑定），支持「确认无误」「重置基线」「封账」操作并记审计。

### 5.5 供应商归属与价格（一期最小化）

- 复用 `users`：通过独立表标记供货方角色（如 `supply_supplier_profiles`），不修改 `users.role` 的既有语义。
- 一期仅记录归属关系与基础单价（可空），不做复杂阶梯价。
- 价格模型预留字段：计费方式（按金额/折扣/自定义）、数值、生效时间、操作人，供二期结算使用。

### 5.6 账本与结算（二期）

保留与 supply-hub 对齐的结构：应收（下游应付我方）/应付（我方应付上游或供应商）/利润、结算单、审批人、付款记录、付款冲正。一期不实现，但表结构需预留主键与状态字段，便于后续扩展。

## 6. 接口约定

### 6.1 本实例作为下游调用上游 new-api（已有接口，直接复用）

鉴权：`Authorization: Bearer <Access Token>`（或登录后 Cookie 会话）+ `New-Api-User: <用户ID>`。

| 用途 | 接口 | 关键字段 |
|---|---|---|
| 身份校验 | `GET /api/user/self` | `id`、`username`、`role`、`status` |
| 换算基准 | `GET /api/status` | `quota_per_unit` |
| 分组清单 | `GET /api/group/`、`GET /api/user/self/groups` | 分组名与说明 |
| 模型清单 | `GET /api/channel/models` | 模型列表 |
| 渠道搜索 | `GET /api/channel/search?p=&page_size=&keyword=&group=&model=&status=` | `data.items[]`、`total` |
| 渠道详情 | `GET /api/channel/:id` | `id/name/status/used_quota/models/group/...` |
| 创建渠道 | `POST /api/channel/` | `mode=single`、`channel.{name,type,key,models,group,status,priority,weight,base_url,setting}` |
| 修改渠道 | `PUT /api/channel/` | `id`、`status` 等 |
| 改状态 | `POST /api/channel/:id/status` | `status`（1 启用 / 2 停用） |

### 6.2 本实例作为上游被下游接入

直接复用本实例现有的管理 API，不新增协议；需要在文档中明确给下游管理员的接入说明（Access Token + `New-Api-User`、所需最小权限、`type=1` 渠道创建约定）。若后续需要降低权限，再在二期评估只读/渠道管理专用令牌。

### 6.3 本实例内部管理接口（新增）

建议路径前缀 `/api/supply/`，仅管理员/根用户（供应商门户接口后续开放）：

- 上游连接：`GET/POST/PUT/DELETE /api/supply/upstreams`，`POST /api/supply/upstreams/:id/test|sync`。
- 同步结果：`GET /api/supply/upstreams/:id/catalog`（分组、模型、渠道快照）。
- 渠道绑定：`GET/POST/DELETE /api/supply/bindings`，`POST /api/supply/bindings/:id/switch`。
- 抄表：`GET /api/supply/usage/summary`、`GET /api/supply/usage/readings`、`GET /api/supply/usage/anomalies`、`POST /api/supply/usage/anomalies/:id/confirm|reset`。
- 配置：`GET/PUT /api/supply/settings`（抄表间隔、保护阈值等）。

所有接口返回遵循现有 new-api 的 `{success, message, data}` 约定。

## 7. 数据模型（新建，前缀 `supply_`）

| 表 | 用途 | 关键字段 |
|---|---|---|
| `supply_upstreams` | 上游 new-api 连接 | `id`、`name`、`endpoint`、`auth_type`（token/login）、`token_enc`、`user_id_header`、`username_enc`、`password_enc`、`mode`、`quota_per_unit`、`status`、`last_sync_at`、`last_error` |
| `supply_upstream_groups` | 上游分组快照 | `upstream_id`、`group_name`、`description`、`synced_at` |
| `supply_upstream_models` | 上游模型快照 | `upstream_id`、`model_name`、`synced_at` |
| `supply_upstream_channels` | 上游渠道清单快照 | `upstream_id`、`remote_id`、`name`、`type`、`status`、`models`、`group`、`used_quota`、`priority`、`weight`、`tag`、`synced_at` |
| `supply_bindings` | 本地对象 ↔ 上游渠道绑定 | `id`、`upstream_id`、`remote_id`、`local_channel_id`（可空）、`supplier_user_id`（可空）、`task_id`（可空）、`phase`（queued/sending/unknown/active/rejected/stopped/archived）、`tracked_from`、`tracked_until`、`archived_at`、`last_raw_units`、`last_per_unit`、`last_observed_at`、`read_issue` |
| `supply_usage_readings` | 抄表读数快照 | `binding_id`、`observed_at`、`raw_units`、`per_unit`、`amount_micro`、`remote_status`、`issue` |
| `supply_usage_deltas` | 增量入账流水 | `binding_id`、`from_units`、`to_units`、`delta_units`、`per_unit`、`delta_micro`、`period_start`、`period_end`、`confirmed` |
| `supply_usage_daily` | 按日汇总 | `day`、`binding_id`、`upstream_id`、`supplier_user_id`、`task_id`、`delta_micro`、`readings` |
| `supply_usage_hourly` | 按小时汇总 | 同上以小时为维度 |
| `supply_supplier_profiles` | 供应商属性（复用 `users`） | `user_id`（唯一）、`enabled`、`remark`、`created_by` |
| `supply_price_plans` | 价格预案（二期使用） | `scope_type`、`scope_id`、`method`、`value`、`effective_from`、`actor_id` |
| `supply_audit_logs` | 审计日志 | `actor_id`、`action`、`target_type`、`target_id`、`detail`、`created_at` |
| `supply_sync_jobs` / `supply_locks` | 同步任务与互斥 | `upstream_id`、`kind`、`state`、`started_at`、`finished_at`、`error`；锁键与持有者 |

设计约束：

- 金额字段用 `decimal`（MySQL/PG）或 `TEXT/NUMERIC` 兼容列（SQLite），由 GORM 映射；一律整数 micro，向下游接口输出时再格式化。
- 唯一约束：`supply_upstream_channels (upstream_id, remote_id)`、`supply_bindings (upstream_id, remote_id)`、`supply_usage_deltas (binding_id, period_end, to_units)` 防重。
- 所有表带 `created_at`/`updated_at`，不含业务删除（用归档/停用）。

## 8. 关键流程

### 8.1 上游接入流程

1. 管理员新增上游 → 填名称、网址、令牌（或账号密码）、`New-Api-User`。
2. 系统调用 `/api/user/self` 校验 → 调用 `/api/status` 读取 `quota_per_unit`。
3. 校验通过后保存（令牌加密），状态置 `open`，触发一次全量同步（分组、模型、渠道清单）。
4. 同步失败按退避重试并显示错误摘要，不阻塞其他上游。

### 8.2 抄表流程

1. 定时任务按上游触发（或手动触发）→ 获取上游级锁。
2. 分页拉取 `/api/channel/search` 全量渠道，写入渠道快照。
3. 逐个已绑定渠道计算增量：
   - 首次：只建基线，不入账。
   - 正常增长：写读数 + 增量流水 + 汇总，更新基线。
   - 下降/消失/单位变化/找不到：标记异常，暂停该渠道自动入账，进入人工确认列表。
4. 释放锁，写同步任务结果与最近同步时间。
5. 单上游失败不影响其他上游；连续失败触发告警标记（页面提示，二期可接 Telegram）。

### 8.3 人工确认流程

1. 管理端查看异常列表（渠道、类型、上次读数、当前读数、影响金额）。
2. 可选操作：确认无误（接受低位数为新基线）、重置基线（以当前值为起点）、封账（停止该渠道抄表）。
3. 所有操作写审计日志；确认后渠道恢复自动抄表。

## 9. 非功能需求

- **精度**：所有换算使用整数运算，先乘后除并四舍五入一次；禁止 `float64` 参与账本累计。
- **性能**：抄表只做分页查询与本地写库；单上游 1000 渠道以内不超时；上游请求带超时与退避。
- **幂等与并发**：任务锁防止重复同步；增量流水的唯一约束兜底；重复执行结果一致。
- **安全**：上游令牌、账号密码加密存储；日志脱敏（不打印令牌、密码、完整 URL 中的敏感参数）；仅管理员可操作供货配置；审计可追溯。
- **多数据库**：新增 model 需在 SQLite / MySQL / PostgreSQL 三种数据库下通过测试；遵循现有迁移方式（GORM AutoMigrate 或项目既有迁移模式）。
- **可观测**：同步任务状态、最近成功时间、错误计数、异常渠道数量在管理端可见。
- **兼容性**：不改变现有 API 行为、数据库已有表结构（只新增表）；不引入新依赖，除非确有必要。

## 10. 分期计划与验收

### 一期验收标准

- 能配置至少两个上游 new-api 连接，连通性校验与 `quota_per_unit` 读取正确。
- 能同步上游分组、模型、渠道清单并可查看快照与差异。
- 能通过管理端在上游创建/启停渠道，并正确建立与 `remote_id` 的绑定。
- 定时抄表按 `used_quota` 增量入账，金额与人工计算（`delta_units / quota_per_unit * 1e6`）一致。
- 骤降、渠道消失、单位变化、首次出现四类场景均能触发保护并进入人工确认，不产生负入账、不重复入账。
- 按渠道/上游/供应商/日期汇总查询正确；新增接口与页面权限仅管理员可用。
- SQLite / MySQL / PostgreSQL 均可正常启动与迁移。

### 二期规划

价格体系 → 双边账本 → 结算审批与付款 → 供应商门户 → 号池与任务 → 链上核对与通知。

## 11. 待确认问题

1. 抄表默认周期与上游最小请求间隔的取值（建议默认 5 分钟，可按上游覆盖）。
2. 是否需要一期就支持"账号密码登录"方式接入上游，还是只支持 Access Token（若上游启用了 2FA，账密方式不可用）。
3. 供应商复用用户后，如何标记与展示（独立关联表 vs 用户标签/分组）；是否需要一期就在渠道绑定上指定供应商。
4. 渠道命名规则（前缀/日期/后缀）是否一期支持，还是手工绑定即可。
5. 一期账本是否需要"汇率/币种"字段（供应商标价常用人民币，上游 new-api 以美元 quota 计）。
6. 本实例作为上游时，是否需要为下游提供只读/受限的管理令牌（避免下游拿到完整管理员权限）；一期是否接受复用现有管理员 Access Token。
7. 是否需要把抄表任务接入 new-api 现有的系统任务/后台任务框架，还是新增独立 goroutine + 配置开关。
