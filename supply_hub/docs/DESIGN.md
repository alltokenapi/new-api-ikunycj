# API Supply Hub 详细设计

> 状态：v0.1 草案（需求已确认，待评审后进入实现）
> 范围：一期（MVP）。目标：一个独立的 Go 后端 + React 前端站点，供超级管理员、一级供应商、二级供应商使用；二级供应商提交渠道到 new-api 主站，hub 从主站拉取渠道累计用量并做汇总。

## 1. 背景与目标

### 1.1 系统定位

`supply_hub`（位于 new-api 仓库 `supply_hub/` 目录）是一个**独立部署**的供应商管理站点。它不转发用户请求，也不做模型计费；真正的流量与计费仍然在 new-api 主站里。hub 的职责：

1. 供应商账号体系（超管 → 一级供应商 → 二级供应商两级树）；
2. 渠道录入、连通性测试、推送/同步到 new-api 主站；
3. 从主站拉取渠道累计用量，生成增量流水与按日汇总，并按供应商树汇总展示。

```text
        浏览器（super_admin / supplier_l1 / supplier_l2）
                          │ HTTPS
                          ▼
              ┌─────────────────────┐
              │   api_supply_hub    │
              │  backend(Go) + web  │
              └──────────┬──────────┘
                         │ ① 推送渠道（/api/channel/*，管理员 token）
                         │ ② 拉取 used_quota（/api/channel/:id、/api/channel/search）
                         ▼
              ┌─────────────────────┐
              │  new-api 主站       │  ← 用户流量 / 模型计费 / used_quota
              └──────────┬──────────┘
                         ▼
                 上游模型服务
```

### 1.2 一期范围

| 项 | 结论 |
|---|---|
| 集成方式 | 方案 A：hub 保存主站地址 + 管理员 token，调用主站 `/api/channel/` 系列接口推送渠道 |
| 二级供应商 | 直接提交到主站；hub 内通过 `parent_id` 隶属于一级供应商，账单按供应商树汇总 |
| 审核 | 无需人工审核；连通性测试通过即可推送，推送成功即生效 |
| 渠道类型 | 支持 new-api 主站全部渠道类型；key 长期维护，可编辑，编辑后必须重测连通性才能再同步 |
| 账单一期 | 只做渠道累计用量的数据汇总（按渠道、按日、按供应商树）；不做按模型明细、不做结算付款 |
| 主站数量 | 一期只连一个主站 |
| 数据库 | 一期 SQLite；使用 DAO/Repository 抽象隔离 SQL，后续可切换 PostgreSQL/MySQL |
| 初始超管 | 初始化命令生成账号密码（如 `supply-hub init-admin --username admin`，密码可由命令生成并只输出一次） |
| 汇总口径 | 默认“包含下属”的汇总，并提供“仅自身”开关 |
| 失败重试 | 推送主站失败走指数退避自动重试，界面展示失败原因 |
| 连通性测试 | 参照 new-api 主站 `controller/channel-test.go` 的渠道测试逻辑（见 §7.3） |

### 1.3 非目标（一期不做）

- 按模型/按请求明细的账单；
- 供应商之间的价格、分成、结算单、付款审批、链上收款；
- 多主站/多环境（测试/生产）；
- 主站侧新增专用供给接口（主站几乎不改）；
- 用 hub 的账号登录主站（两边账号体系独立）。

---

## 2. 总体架构

### 2.1 组件

```text
supply_hub/
├── backend/                 Go 服务（单二进制，内嵌前端产物亦可）
│   ├── cmd/supply-hub/      入口（serve / init-admin / migrate 等子命令）
│   ├── internal/
│   │   ├── config/          配置加载（env + 命令行）
│   │   ├── model/           实体与 DAO 接口
│   │   ├── store/sqlite/    GORM + SQLite 实现（可扩展 store/postgres）
│   │   ├── crypto/          AES-256-GCM 凭证加密
│   │   ├── auth/            登录、会话、密码哈希、RBAC
│   │   ├── mainsite/        new-api 主站客户端（渠道推送/查询、状态探测）
│   │   ├── channel/         渠道测试、推送编排、状态机
│   │   ├── usage/           抄表、增量、日汇总、供应商树汇总
│   │   ├── scheduler/       后台任务（推送重试、用量拉取）
│   │   ├── api/             HTTP 路由与处理器
│   │   └── audit/           审计日志
│   └── go.mod
├── web/                     React + TypeScript 前端
│   ├── src/
│   │   ├── pages/           登录、供应商、渠道、账单、任务、设置
│   │   ├── components/      通用组件
│   │   ├── api/             请求封装
│   │   └── i18n/            中英文词条
│   └── package.json
└── docs/
    └── DESIGN.md            本文档
```

- 后端单进程即可（API + 内嵌调度器）；无需拆多个 worker。
- 前端构建产物部署时可由后端通过 `WEB_DIST=web/dist` 静态托管，也可独立由 Nginx 托管。
- 端口建议 3002（避开主站的 3000/3001）。

### 2.2 运行时与调度

- 后台任务：推送重试、用量拉取、主站连接健康检查；
- 调度器单实例即可（一期单实例部署），任务记录存 `sync_jobs` 表，重启可恢复；
- 用量拉取默认间隔 300s（可配），按渠道调用主站 `GET /api/channel/:id`；
- 推送重试：指数退避，`1m → 2m → 4m → 8m → ...`，最大间隔 30m，最多 8 次；超过后状态 `failed`，人工“重试”可重置。

### 2.3 部署形态

- 单二进制 `supply-hub serve`，SQLite 文件放 `./data/supply-hub.db`；
- 配置用环境变量（`.env` 可选）：`PORT`、`DB_DSN`、`SUPPLY_ENCRYPTION_KEY`、`SESSION_SECRET`、`MAIN_SITE_URL` 等（见 §10）；
- 初始化：`supply-hub init-admin --username admin` 生成超管并打印一次性初始密码；
- 迁移：`supply-hub migrate` 自动建表/升级（SQLite 下用 GORM AutoMigrate 或版本化 SQL 均可，建议版本化 SQL 以便后续切库）。

---

## 3. 角色与权限

### 3.1 角色

| 角色值 | 名称 | 创建者 | 说明 |
|---|---|---|---|
| `super_admin` | 超级管理员 | 初始化命令 | 全站管理 |
| `supplier_l1` | 一级供应商 | 超管 | 可创建/停用二级供应商，管理自己的渠道，查看自己+下级账单 |
| `supplier_l2` | 二级供应商 | 一级供应商 | 管理自己的渠道，查看自己的账单 |

### 3.2 权限矩阵

| 能力 | super_admin | supplier_l1 | supplier_l2 |
|---|---|---|---|
| 登录/改密 | ✓ | ✓ | ✓ |
| 供应商管理（创建/停用/重置密码） | 全部 | 仅自己的二级 | ✗ |
| 渠道创建/编辑/测试/提交/停用/删除 | 全部 | 自己的 | 自己的 |
| 查看渠道 | 全部 | 自己+下级 | 仅自己 |
| 账单汇总（默认含下属） | 全部 | 自己+下级 | 仅自己 |
| 账单增量流水 | 全部 | 自己+下级（仅其渠道） | 仅自己渠道 |
| 账单异常记录/处理 | 全部 | 自己+下级（仅其渠道） | 仅自己渠道（不可处理） |
| 账单“仅自身”开关 | ✓ | ✓ | 无意义（无下属） |
| 主站连接与系统设置 | ✓ | ✗ | ✗ |
| 任务队列/审计日志 | ✓ | 自己的 | 自己的 |
| 手动触发用量拉取 | 全部 active 渠道 | 自己+下级的 active 渠道 | 仅自己的 active 渠道 |

**账单归属隔离（硬约束）**：所有账单数据（汇总、增量流水、异常记录、手动拉取）一律按渠道归属过滤——二级供应商只能看到自己渠道的账单；一级供应商只能看到自己及下属二级渠道的账单；与当前账号无关的其他供应商/渠道的账单数据一律不可见（包括通过 `channel_id` 指定查询、或按异常 id 处理时，后端均做归属校验，越权返回 403 或空结果）。

要点：

- 一级供应商创建二级供应商时只校验 `parent_id` 是自己，无需超管审批。
- 删除供应商采用“停用”而不是物理删除；停用后其账号不能登录，已推送的渠道可批量停用（可选，默认只禁用登录，不动主站渠道）。
- 权限校验集中在后端中间件 + 业务层（按 `owner_id` / `owner_path` 过滤），前端只做展示。

### 3.3 账号树与可见性

- 每个账号存 `parent_id`、`level`（1 或 2）、`root_l1_id`（一级供应商的 id，供二级快速上卷）。
- 查询“自己+下级”时使用 `owner_id IN (self, children...)` 或 `root_l1_id = ?`（二级的行带一级 id），两种均可在 SQL 层完成。
- 供应商停用：一级账号停用只影响其自身登录与操作，**不级联影响下级二级账号** 的登录与操作；二级账号停用同理只影响自身。

---

## 4. 核心流程

### 4.1 首次部署与初始化

1. `supply-hub migrate` 建表；
2. `supply-hub init-admin --username admin` 创建超管（生成随机密码并只打印一次，或 `--password` 指定）；
3. 启动 `supply-hub serve`，浏览器打开，超管登录；
4. 「系统设置」填主站地址、管理员 token、管理员用户 id，点“测试连接”；
   - 调 `GET /api/status` 取 `quota_per_unit`；
   - 调 `GET /api/user/self` 校验角色（role >= 管理员）与未禁用；
5. 创建一级供应商账号（可复制初始密码）。

### 4.2 渠道生命周期

```text
draft（草稿）
  │ 保存
  ▼
testing（测试中）──失败──► failed_test（可重试测试/编辑后重测）
  │ 成功
  ▼
tested（已连通）
  │ 提交
  ▼
pushing（推送中）──失败──► push_failed（指数退避重试中 / 可人工重试）
  │ 成功（拿到 remote_channel_id）
  ▼
active（主站生效）──停用──► disabled（同步主站 status=2）
  │ 编辑（key/base_url/models/...）
  ▼
tested（需重新测试通过才能再推送更新）
```

- 状态枚举与含义：

| 状态 | 说明 |
|---|---|
| `draft` | 刚保存/编辑过，未测试 |
| `testing` | 测试请求进行中 |
| `tested` | 最近一次连通性测试通过，可推送 |
| `failed_test` | 测试失败，记录失败原因与时间 |
| `pushing` | 正在推送主站 |
| `push_failed` | 推送主站失败，重试中或等待人工重试 |
| `active` | 主站已创建且同步完成，可抄表 |
| `disabled` | 供应商停用，已同步主站 status=2 |

- **编辑规则**：修改 key / base_url / type / models / group 等任何影响连通的字段 → 渠道状态回到 `tested` 或 `draft`，必须重新测试通过后才能推送更新；只改名称/备注等不影响连通性的字段可直接推送更新。
- **删除规则**：`draft/tested/failed_test` 可直接删除；`active` 删除需同步调用主站 `DELETE /api/channel/:id`，成功后本地删除（或软删除归档）。
- **停用/启用**：`active ↔ disabled`，调用主站 `POST /api/channel/:id/status`（`{"status":2}` / `{"status":1}`）。

### 4.3 连通性测试（参照 new-api 主站 channel-test.go）

- 测试由 hub **直接根据渠道配置发起**（因为此时渠道还没到主站），不调用主站的 `GET /api/channel/test/:id`。
- 选择测试模型：渠道自身 `test_model` → 渠道 `models` 的第一个 → 兜底 `gpt-4o-mini`。
- 决定请求路径：
  - 默认 `POST {base_url}/v1/chat/completions`；
  - 模型含 `embedding` / `bge-` / `m3e` 或渠道类型为 MokaAI → `/v1/embeddings`；
  - 模型含 `rerank` → `/v1/rerank`；
  - 模型含 `codex` → `/v1/responses`；
  - 模型以 `-compact` 后缀结尾 → `/v1/responses/compact`；
  - VolcEngine 且模型含 `seedream` → `/v1/images/generations`；
  - 允许渠道配置 `endpoint_type` 覆盖（与主站 `EndpointType` 对齐：OpenAI / Anthropic / Gemini / Embeddings / ImageGeneration / JinaRerank / OpenAIResponse / OpenAIResponseCompact）。
- 请求体：
  - chat / anthropic / gemini：`{"model": "...", "messages":[{"role":"user","content":"hi"}], "max_tokens":16}`（gemini 的 max_tokens 用 3000，与主站一致）；
  - embedding：`{"model":"...","input":["hello world"]}`；
  - image：`{"model":"...","prompt":"a cute cat","n":1,"size":"1024x1024"}`；
  - rerank：`{"model":"...","query":"What is Deep Learning?","documents":["Deep Learning is a subset of machine learning.","Machine learning is a field of artificial intelligence."],"top_n":2}`；
  - responses：`{"model":"...","input":[{"role":"user","content":"hi"}]}`。
- 鉴权与头：`Authorization: Bearer <key>`；Anthropic 用 `x-api-key` + `anthropic-version`；Gemini 用 `x-goog-api-key`；按渠道类型补齐（hub 维护一份与主站一致的适配表，一期至少覆盖 OpenAI 兼容、Anthropic、Gemini、Azure、Ollama 等主流类型；其余未知类型允许“人工确认绕过测试”并打标 `untested`）。
- 判定：
  - HTTP 2xx 且响应体不含 `error` 字段 → 成功，记录耗时 `response_time_ms`；
  - 非 2xx 或响应含错误 → 失败，记录脱敏后的错误信息（截断到 512 字）；
  - 流式：一期默认非流式；保留 `stream` 开关，`stream=true` 时要求出现 `data:` 事件且看到 `[DONE]` 或有效 chunk。
- 超时：单次测试 15s（可配）；不自动重试（用户可手动重测）。
- 不支持的渠道类型（主站明确列出的）：Midjourney、MidjourneyPlus、SunoAPI、Kling、Jimeng、DoubaoVideo、Vidu —— hub 标记 `test_supported=0`，允许人工确认后直接提交（需二次确认弹窗，渠道上标 `untested`）。

### 4.4 推送/同步到主站

- 请求鉴权：`Authorization: Bearer <主站管理员 token>` + `New-Api-User: <主站管理员用户 id>`（与主站 `middleware/auth.go` 要求一致）。
- **创建**：`POST /api/channel/`
  ```json
  {
    "mode": "single | batch | multi_to_single",
    "multi_key_mode": "random | polling",
    "batch_add_set_key_prefix_2_name": false,
    "channel": {
      "name": "...", "type": 1, "key": "...", "base_url": "...",
      "openai_organization": null, "models": "a,b", "group": "default",
      "model_mapping": null, "priority": null, "weight": null, "test_model": null,
      "auto_ban": 1, "status": 1, "status_code_mapping": null, "tag": null, "remark": "",
      "setting": "{\"force_format\":false,...}", "param_override": null, "header_override": null,
      "settings": "{...按类型写入 vertex_key_type / aws_key_type / allow_service_tier / upstream_model_update_* / advanced_custom 等}",
      "other": ""
    }
  }
  ```
  主站 `AddChannel` 返回 `{"success":true}`，**不返回渠道 id**（已核对主站源码 `controller/channel.go:698`），因此创建成功后需要按名称/关键字在 `GET /api/channel/search?keyword=<name>` 中回查拿 id（失败则视为推送失败并重试；重试前先查一次避免重复创建）。
- **更新**：`PUT /api/channel/`，body 带 `id`（主站渠道 id）与要改的字段；**不能带 `status` 字段**（主站会拒绝），空的可空字段显式传 `""` 以便 GORM 清空；多 key 渠道通过 `key_mode: append|replace` 更新 key。

### 4.4.1 渠道类型与创建方式（完全对齐 new-api 主站）

渠道创建/编辑规则完全移植自 new-api 主站（`controller/channel.go`、`web/default/src/features/channels/*`），hub 不做简化：

- **渠道类型**：支持主站全部类型（`CHANNEL_TYPES`，1–58，含缺口），前端显示顺序与主站 `CHANNEL_TYPE_DISPLAY_ORDER` 一致。
- **创建方式**（`mode`）：
  - `single`：单个 key 创建一个渠道；
  - `batch`：每行一个 key，分别创建多个渠道；可勾选 `batch_add_set_key_prefix_2_name` 以 key 前 8 位区分渠道名（多个 key 时同名会冲突，需开启）；
  - `multi_to_single`：多个 key 合并为一个多 key 渠道（`is_multi_key`），策略 `multi_key_mode` 为 `random` 或 `polling`。
  - Codex（57）与 Vertex AI API Key 模式仅支持 `single`。
- **按类型不同的字段与校验**（前端 `channelForm.ts` + 后端 `internal/channel/validate.go` 双重校验）：
  - 3 Azure：`base_url`（Endpoint）与 `other`（默认 API 版本）必填，可选 `azure_responses_version`；
  - 8 Custom：`base_url`（完整地址，支持 `{model}`）必填；
  - 18 Xunfei：`other`（模型版本，默认 `v2.1`）必填；21 AI Proxy Library：`other`（Knowledge Base ID）必填；
  - 22 FastGPT：`base_url` 可选（私有部署地址）；36 SunoAPI：`base_url`（非 Chat API）必填；
  - 39 Cloudflare：`other`（Account ID）必填；49 Coze：`other`（Agent ID）必填；
  - 20 OpenRouter：企业账号开关（`settings.openrouter_enterprise`）；
  - 33 AWS：`aws_key_type`（`ak_sk` / `api_key`），key 格式 `AccessKey|SecretAccessKey|Region`；
  - 41 Vertex AI：`vertex_key_type`（`json` 支持上传多个 Service Account JSON 文件，批量/多 key 时必须是 JSON 数组；`api_key` 不支持批量）、`other` 为含 `default` 键的部署地区 JSON；
  - 45 VolcEngine：`base_url` 预设北京/东南亚地址；57 Codex：key 为含 `access_token` 与 `account_id` 的 JSON，且只允许 `single`；
  - 58 Advanced Custom：`settings.advanced_custom` 路由配置（`incoming_path` / `upstream_path` / `converter` / `models` / `auth`），使用相对 upstream path 时 `base_url` 必填；前端提供可视化路由编辑器与模板；
  - 其余类型：通用 `base_url`（留空用主站默认）。
- **通用字段**：`openai_organization`（类型 1）、`models`（必填）、`group`（必填，逗号分隔）、`model_mapping`（值为字符串的 JSON 对象）、`status_code_mapping`（100–599 的 HTTP 状态码映射）、`priority`、`weight`、`test_model`、`auto_ban`、`tag`、`remark`（≤255）、`param_override`、`header_override`。
- **setting / settings**：`setting` 固定输出 `force_format`（仅类型 1）、`thinking_to_content`、`proxy`、`pass_through_body_enabled`、`system_prompt`、`system_prompt_override`；`settings` 按类型增删 `vertex_key_type`、`azure_responses_version`、`openrouter_enterprise`、`aws_key_type`、`allow_service_tier`（1/14/57）、`disable_store` / `allow_safety_identifier` / `allow_include_obfuscation`（1/57）、`allow_inference_geo`、`allow_speed` / `claude_beta_query`（14）、`disable_task_polling_sleep`、`upstream_model_update_*`（可拉取模型的类型）、`advanced_custom`（58）。
- **多 key 编辑**：编辑多 key 渠道时 key 留空表示不变；填写新 key 时 `key_mode=append` 追加去重、`replace` 覆盖；key 变更后 `key_version+1`，需重新测试连通性才能再次同步主站。
- **启停**：`POST /api/channel/:id/status`，body `{"status": 1|2}`。
- **删除**：`DELETE /api/channel/:id`。
- **推送前**：确认渠道状态为 `tested`；主站连接“测试连接”通过。
- **推送后**：保存 `remote_channel_id`、`remote_synced_at`，渠道状态 `active`。
- **失败重试**：写入 `push_jobs`（或复用 `sync_jobs`），指数退避重试（见 §2.2）；界面展示最近一次失败原因、重试次数、下次重试时间；支持“立即重试”和“取消重试”。

### 4.5 用量抄表与账单汇总

- 调度器每 `usage_pull_interval`（默认 300s）对每个 `active` 渠道：
  1. 调主站 `GET /api/channel/:id` 读取 `used_quota`（累计）；
  2. 与 `usage_channel_state.last_used_quota` 比较：
     - 首次（无基线）：写基线，不产生 delta；
     - 增长：`delta_units = used_quota - last`，`delta_micro = round(delta_units * 1_000_000 / quota_per_unit)`（整数运算，四舍五入），写 `usage_deltas`、按日 upsert `usage_daily`、更新状态；
     - 相等：只更新 `last_observed_at`；
     - 回退（`used_quota < last`）：记异常 `usage_issues`（kind=`regress`），暂停该渠道入账直到人工确认或连续正常；
     - 主站 `quota_per_unit` 变化：记 `unit_change` 异常并暂停入账（与主站供给中心抄表逻辑一致）。
- 金额单位：`micro=1 USDT/1e6`，全链路 int64，显示时格式化为 `$0.002352` 或 `0.002352 USDT`。
- 供应商树汇总：
  - `usage_daily` 存 `owner_id`（渠道归属供应商）与 `root_l1_id`；
  - 查询“含下属”：`WHERE root_l1_id = ?`（对于一级）或 `WHERE owner_id IN (...)`；查询“仅自身”：`WHERE owner_id = ?`；
  - 支持按日、按渠道、按供应商分组。
- 主站 `used_quota` 的单位是 quota（整数），不要与主站的 `quota_per_unit`（默认 500000）混淆；换算函数与主站供给中心保持一致。

---

## 5. 数据库设计

> 所有表使用整型主键、UTC 时间戳（秒，int64）。SQLite 建表用版本化 SQL（`migrations/0001_init.sql`）；DAO 接口不暴露 GORM 类型，便于切换 PostgreSQL/MySQL。

### 5.1 表清单

| 表 | 说明 |
|---|---|
| `users` | 账号（超管/一级/二级） |
| `sessions` | 登录会话 |
| `main_site` | 主站连接配置（单行，id=1） |
| `channels` | 渠道 |
| `channel_tests` | 连通性测试记录 |
| `push_jobs` | 渠道推送主站任务（含重试） |
| `usage_channel_state` | 每个渠道的抄表基线 |
| `usage_snapshots` | 每次抄表读数（可选，保留近期） |
| `usage_deltas` | 增量流水 |
| `usage_daily` | 按日汇总 |
| `usage_issues` | 抄表异常（回退/单位变化） |
| `sync_jobs` | 定时任务/手动任务运行记录 |
| `settings` | 键值设置（可配项） |
| `audit_logs` | 审计日志 |

### 5.2 字段定义

**users**

| 列 | 类型 | 说明 |
|---|---|---|
| id | INTEGER PK | |
| username | TEXT UNIQUE | |
| password_hash | TEXT | bcrypt/argon2id |
| display_name | TEXT | |
| role | TEXT | `super_admin` / `supplier_l1` / `supplier_l2` |
| parent_id | INTEGER | 二级→一级；其余 0 |
| root_l1_id | INTEGER | 一级自己和其下二级都指向一级 id |
| status | INTEGER | 1 启用 / 2 停用 |
| remark | TEXT | |
| created_by | INTEGER | |
| created_at / updated_at | INTEGER | unix 秒 |

**sessions**

| 列 | 类型 | 说明 |
|---|---|---|
| id | INTEGER PK | |
| user_id | INTEGER | |
| token_hash | TEXT UNIQUE | 随机 token 的哈希 |
| ip | TEXT | |
| user_agent | TEXT | |
| expires_at | INTEGER | |
| created_at | INTEGER | |

**main_site**

| 列 | 类型 | 说明 |
|---|---|---|
| id | INTEGER PK | 固定 1 |
| endpoint | TEXT | 如 `http://127.0.0.1:3000` |
| admin_token_enc | TEXT | AES-256-GCM 密文 |
| admin_token_hint | TEXT | 尾 4 位 |
| admin_user_id | INTEGER | `New-Api-User` 头 |
| quota_per_unit | INTEGER | 来自 `/api/status` |
| last_checked_at | INTEGER | |
| last_check_ok | INTEGER | 0/1 |
| last_check_error | TEXT | |

**channels**

| 列 | 类型 | 说明 |
|---|---|---|
| id | INTEGER PK | |
| owner_id | INTEGER | 供应商用户 id |
| root_l1_id | INTEGER | 冗余，便于上卷 |
| name | TEXT | |
| type | INTEGER | 与主站 channel type 一致 |
| base_url | TEXT | |
| key_enc | TEXT | 渠道 key 密文 |
| key_hint | TEXT | 尾 4 位 |
| key_version | INTEGER | 每次更新 key 递增 |
| models | TEXT | 逗号分隔 |
| group_name | TEXT | 主站 `group` 字段 |
| priority | INTEGER | |
| weight | INTEGER | |
| setting | TEXT | 主站 `setting` JSON 字符串 |
| test_model | TEXT | 可选 |
| endpoint_type | TEXT | 可选覆盖 |
| remark | TEXT | |
| status | TEXT | 状态机（见 §4.2） |
| test_supported | INTEGER | 1 支持自动测试 |
| last_test_ok | INTEGER | 0/1 |
| last_test_error | TEXT | |
| last_test_at | INTEGER | |
| remote_channel_id | INTEGER | 主站渠道 id |
| remote_synced_at | INTEGER | |
| remote_sync_error | TEXT | |
| created_by / created_at / updated_at | | |

唯一：`(owner_id, name)`（同一归属下渠道名唯一）。

**channel_tests**

| 列 | 说明 |
|---|---|
| id, channel_id, ok, model, request_path, http_status, response_time_ms, error, created_at |

**push_jobs**

| 列 | 说明 |
|---|---|
| id, channel_id, action(`create`/`update`/`status`/`delete`), payload(JSON), state(`pending`/`running`/`succeeded`/`failed`), attempts, next_retry_at, last_error, created_at, updated_at, finished_at |

**usage_channel_state**

| 列 | 说明 |
|---|---|
| channel_id PK, last_used_quota, last_observed_at, baseline_set, last_per_unit, issue_kind, updated_at |

**usage_deltas**

| 列 | 说明 |
|---|---|
| id, channel_id, owner_id, root_l1_id, from_units, to_units, delta_units, delta_micro, per_unit, period_start, period_end, created_at |

唯一：`(channel_id, to_units, period_end)`（幂等）。

**usage_daily**

| 列 | 说明 |
|---|---|
| id, day (`YYYY-MM-DD` UTC), channel_id, owner_id, root_l1_id, delta_units, delta_micro, readings, updated_at |

唯一：`(day, channel_id)`。

**usage_issues**

| 列 | 说明 |
|---|---|
| id, channel_id, kind(`regress`/`unit_change`/`absent`), state(`open`/`resolved`), detail, prev_units, cur_units, created_at, resolved_at, resolved_by |

**sync_jobs**

| 列 | 说明 |
|---|---|
| id, type(`usage_pull`/`push_retry`/`main_site_check`), trigger(`schedule`/`manual`), state, summary(JSON), error, started_at, finished_at, created_at |

**settings**

| 列 | 说明 |
|---|---|
| key PK, value, updated_at |

**audit_logs**

| 列 | 说明 |
|---|---|
| id, actor_id, action, target_type, target_id, detail(JSON，脱敏), ip, created_at |

### 5.3 DAO 接口（internal/model，示例签名）

```go
type UserRepo interface {
    Create(ctx context.Context, u *User) error
    GetByID(ctx context.Context, id int64) (*User, error)
    GetByUsername(ctx context.Context, username string) (*User, error)
    List(ctx context.Context, f UserFilter) ([]*User, int64, error)
    Update(ctx context.Context, u *User) error
    UpdatePassword(ctx context.Context, id int64, hash string) error
    SetStatus(ctx context.Context, id int64, status int) error
}

type MainSiteRepo interface {
    Get(ctx context.Context) (*MainSite, error)
    Save(ctx context.Context, m *MainSite) error
}

type ChannelRepo interface {
    Create(ctx context.Context, c *Channel) error
    Update(ctx context.Context, c *Channel) error
    GetByID(ctx context.Context, id int64) (*Channel, error)
    List(ctx context.Context, f ChannelFilter) ([]*Channel, int64, error)
    ListActive(ctx context.Context) ([]*Channel, error)
    Delete(ctx context.Context, id int64) error
}

type ChannelTestRepo interface {
    Insert(ctx context.Context, t *ChannelTest) error
    ListByChannel(ctx context.Context, channelID int64, limit int) ([]*ChannelTest, error)
}

type PushJobRepo interface {
    Enqueue(ctx context.Context, j *PushJob) error
    ClaimDue(ctx context.Context, now int64, limit int) ([]*PushJob, error)
    Update(ctx context.Context, j *PushJob) error
    ListByChannel(ctx context.Context, channelID int64, limit int) ([]*PushJob, error)
}

type UsageRepo interface {
    GetState(ctx context.Context, channelID int64) (*UsageChannelState, error)
    SaveState(ctx context.Context, s *UsageChannelState) error
    InsertDelta(ctx context.Context, d *UsageDelta) (bool, error) // 返回是否新插入
    UpsertDaily(ctx context.Context, d *UsageDaily) error
    Summarize(ctx context.Context, f SummaryFilter) ([]UsageSummaryRow, error)
    ListDeltas(ctx context.Context, f DeltaFilter) ([]*UsageDelta, int64, error)
    InsertIssue(ctx context.Context, i *UsageIssue) error
    ResolveIssue(ctx context.Context, id int64, by int64) error
}

type SettingRepo interface { Get(ctx, key) (string, error); Set(ctx, key, value) error }
type AuditRepo   interface { Insert(ctx, a *AuditLog) error; List(ctx, f AuditFilter) ([]*AuditLog, int64, error) }
```

- 实现：`internal/store/sqlite`（GORM + `glebarez/sqlite`，与主站一致，纯 Go 无 CGO）；将来新增 `internal/store/postgres` 实现同一组接口即可切换。
- 事务：`store` 层提供 `WithTx(ctx, fn)`，跨表写（如 delta + daily + state）在一个事务里。

---

## 6. API 清单

> 所有接口前缀 `/api`，返回 `{"success": bool, "message": string, "data": ...}`。除登录外均需登录态（Cookie 或 `Authorization: Bearer <session token>`）；管理接口需 `super_admin`。

### 6.1 认证

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/auth/login` | `{username, password}` → 会话 token/cookie |
| POST | `/api/auth/logout` | |
| GET | `/api/auth/me` | 当前用户信息（id、username、role、parent_id） |
| POST | `/api/auth/change-password` | `{old_password, new_password}` |

### 6.2 供应商管理

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/suppliers` | super_admin / supplier_l1 | 列表（树形或平铺+parent_id） |
| POST | `/api/suppliers` | super_admin 建一级；supplier_l1 建二级 | `{username, display_name, role, parent_id, remark}` → 返回初始密码（仅一次） |
| PUT | `/api/suppliers/:id` | 上级/超管 | 改显示名、备注 |
| POST | `/api/suppliers/:id/status` | 上级/超管 | `{status: 1|2}` |
| POST | `/api/suppliers/:id/reset-password` | 上级/超管 | 返回新密码（仅一次） |

### 6.3 渠道管理

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/channels` | 筛选：status、owner_id（super_admin/上级）、keyword；分页 |
| POST | `/api/channels` | 创建草稿 `{name, type, base_url, key, models, group, priority, weight, setting, test_model, endpoint_type, remark}` |
| GET | `/api/channels/:id` | 详情（不返回 key 明文，只返回 `key_hint`） |
| PUT | `/api/channels/:id` | 编辑（key 为空表示不变）；影响连通性的字段变更后状态回退到 draft/tested |
| DELETE | `/api/channels/:id` | 草稿/未推送直接删；已推送走同步删除 |
| POST | `/api/channels/:id/test` | 触发连通性测试，返回结果（耗时、错误） |
| GET | `/api/channels/:id/tests` | 测试历史 |
| POST | `/api/channels/:id/push` | 推送/同步到主站（创建或更新）；返回任务 id |
| POST | `/api/channels/:id/status` | `{status: 1|2}` 启用/停用（同步主站） |
| POST | `/api/channels/:id/retry` | 手动重试失败的推送任务 |
| GET | `/api/channels/:id/push-jobs` | 推送任务与重试状态 |

### 6.4 账单/用量

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/usage/summary` | 参数：`from`、`to`（UTC `YYYY-MM-DD`）、`group_by`（`day`/`channel`/`supplier`/`owner`）、`scope`（`tree` 含下属 / `self` 仅自身）、`channel_id`；返回行与合计 |
| GET | `/api/usage/deltas` | 参数：`channel_id`、`from`/`to`（unix 或日期）、分页 |
| GET | `/api/usage/readings` | 渠道最近读数（可选） |
| GET | `/api/usage/issues` | 异常列表（open/resolved） |
| POST | `/api/usage/issues/:id/resolve` | 人工处理异常（如确认回退） |
| POST | `/api/usage/pull` | 手动触发一次用量拉取（super_admin） |

### 6.5 主站连接与设置

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/main-site` | super_admin | 返回 endpoint、admin var 尾号、quota_per_unit、最近检查结果（不返回 token） |
| PUT | `/api/main-site` | super_admin | 保存 endpoint / admin token（空表示不变）/ admin_user_id |
| POST | `/api/main-site/test` | super_admin | 调 `/api/status` + `/api/user/self`，更新 quota_per_unit |
| GET | `/api/settings` | super_admin | 同步间隔、重试参数、时区等 |
| PUT | `/api/settings` | super_admin | 更新 |

### 6.6 任务与审计

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/sync-jobs` | 任务运行记录（分页，可按 type/state 过滤） |
| GET | `/api/audit-logs` | 审计日志（super_admin 全部；供应商看自己的） |

---

## 7. 主站对接细节

### 7.1 配置项

- `endpoint`：主站 base URL（如 `http://127.0.0.1:3000`）；
- `admin_token`：主站管理员 Access Token，AES-256-GCM 加密落库，界面只显示尾 4 位；比照主站供给中心 `service/supply/crypto.go` 的实现（`v1:` 前缀 + base64）。
- `admin_user_id`：写 `New-Api-User` 头；该头缺失时主站 `middleware/auth.go` 会返回 401。
- 每次调用主站的 HTTP 头：`Authorization: Bearer <token>`、`New-Api-User: <id>`。

### 7.2 主站接口对照

| 用途 | 主站接口 | 备注 |
|---|---|---|
| 连接测试 | `GET /api/status`、`GET /api/user/self` | 校验 `quota_per_unit > 0`，角色需管理员（role >= 10）且未禁用 |
| 创建渠道 | `POST /api/channel/` | body 见 §4.4；返回无 id，需回查 |
| 回查 id | `GET /api/channel/search?keyword=<name>` | 按名称匹配取 id |
| 更新渠道 | `PUT /api/channel/` | body 带 `id`；主站不接受 `status` 字段 |
| 启停 | `POST /api/channel/:id/status` | `{"status":1}` 或 `{"status":2}` |
| 删除 | `DELETE /api/channel/:id` | |
| 读用量 | `GET /api/channel/:id` | 取 `used_quota`（累计） |
| 列表 | `GET /api/channel/search?keyword=...&p=...&page_size=...` | 备选批量拉取 |
| 主站测试（可选） | `GET /api/channel/test/:id?model=...` | 推送后可定期复测，非一期必须 |

权限说明（主站 `router/channel-router.go`）：读取需要 `ChannelRead`，创建/删除需要 `ChannelSensitiveWrite`，启停/测试需要 `ChannelOperate`，更新需要 `ChannelWrite`；用超管 token 即可全部满足。**注意**：`POST /api/channel/:id/key` 只有 root 且需安全验证，hub 不调用。

### 7.3 连通性测试规则（与主站 channel-test.go 对齐）

- 模型选择、请求路径与请求体见 §4.3；
- 主站不支持自动测试的类型：Midjourney、MidjourneyPlus、SunoAPI、Kling、Jimeng、DoubaoVideo、Vidu；
- 响应判定：HTTP 2xx 且无 `error` 字段；流式需看到 `data:` 与 `[DONE]`；
- 记录 `response_time_ms` 与错误原文（脱敏、截断 512）；
- 超时 15s。

### 7.4 推送重试策略

- 触发：`push_jobs.state=pending` 且 `next_retry_at <= now`；
- 退避：第 n 次失败后延迟 `min(60s * 2^(n-1), 1800s)`，即 1m、2m、4m、8m、16m、30m...；
- 最多 8 次，超过后 `state=failed`，界面显示“已达最大重试次数”，可人工点击“重试”重置计数；
- 幂等：重试前先按名称/`remote_channel_id` 查主站，避免重复创建；
- 错误分类（建议）：
  - 网络/超时/5xx → 重试；
  - 401/403、400 等 4xx 业务错误 → 不重试，直接失败并展示主站 `message`（用户需修正配置后手动重试）。

### 7.5 用量拉取

- 默认 300s 一轮，可配；
- 逐渠道 `GET /api/channel/:id`；失败按同样退避重试下一轮（不阻塞其他渠道）；
- 与上次读数比较按 §4.5 处理；`quota_per_unit` 变化触发 `unit_change` 异常并暂停入账；
- 拉取时若发现主站渠道已不存在（404）→ 记 `absent` 异常并跳过抄表。

---

## 8. 前端页面清单

| 页面 | 路由 | 角色 | 内容 |
|---|---|---|---|
| 登录 | `/login` | 全部 | 用户名/密码 |
| 概览 | `/` | 全部 | 用量卡片（今日/近7天/本月）、渠道状态统计 |
| 供应商 | `/suppliers` | super_admin / supplier_l1 | 树形列表；新增/停用/重置密码；二级仅看自己 |
| 渠道 | `/channels` | 全部（按归属过滤） | 列表（状态、最近测试、主站 id）；新建/编辑抽屉；测试按钮、提交/同步按钮、启停、删除；失败原因与重试 |
| 账单 | `/bills` | 全部 | 汇总卡（group_by 切换、日期范围、仅自身开关）；增量流水表；异常列表 |
| 任务 | `/jobs` | 全部（按归属） | 推送重试、用量拉取记录 |
| 设置 | `/settings` | super_admin | 主站连接（地址、token、用户 id、测试连接）、同步间隔、重试参数 |
| 个人 | `/profile` | 全部 | 修改密码 |

交互要点：

- 渠道 key 只在创建/编辑时输入，任何页面不回显，只显示 `••••尾号`；
- 提交前若 `last_test_ok=0`，按钮禁用并提示先测试；
- 主站推送失败时显示主站返回的原始错误（截断）与重试倒计时；
- 账单页日期默认为最近 7 天（UTC），可按日/按渠道/按供应商分组；“仅自身”开关仅一级供应商与超管可见；页面明确提示当前账号可见范围（二级：仅自己渠道的账单；一级：自己及下属渠道；超管：全部）；
- 账单页「从主站拉取」按当前账号可见范围拉取 active 渠道，「刷新」仅重新读取本地已入库数据。

---

## 9. 安全设计

- 凭证加密：`SUPPLY_ENCRYPTION_KEY`（32 字节 hex）必填；未配置时拒绝保存主站 token、渠道 key，接口返回明确错误；AES-256-GCM，密文前缀 `v1:`；
- 任何接口不回显明文 token/key；列表只返回 `hint`（尾 4 位）；日志与审计脱敏；
- 登录：bcrypt/argon2id 哈希；登录限流（IP+用户名）；会话 token 存哈希，Cookie `HttpOnly; SameSite=Lax; Secure`（HTTPS 下）；
- RBAC 在路由中间件 + 处理器内双重校验，按 `owner_id/root_l1_id` 过滤数据；
- 主站 token 仅超管可配置；只有 `internal/mainsite` 包内能解密；
- 审计日志记录：登录、创建/停用供应商、渠道创建/编辑/测试/提交/删除、主站配置修改、异常处理；
- SSRF：主站地址与渠道 base_url 仅允许 http/https；若需要禁止私网地址可加配置项（默认允许，便于内网部署联调）。

---

## 10. 环境变量与部署

| 变量 | 默认 | 说明 |
|---|---|---|
| `PORT` | `3002` | 监听端口 |
| `DB_DSN` | `./data/supply-hub.db` | SQLite 路径 |
| `SUPPLY_ENCRYPTION_KEY` | 必填 | 32 字节 hex，凭证加密 |
| `SESSION_SECRET` | 可选 | 会话签名/辅助密钥 |
| `USAGE_PULL_INTERVAL_SECONDS` | `300` | 用量拉取间隔 |
| `PUSH_RETRY_MAX` | `8` | 推送最大重试次数 |
| `PUSH_RETRY_BASE_SECONDS` | `60` | 退避基数 |
| `HTTP_CLIENT_TIMEOUT_SECONDS` | `15` | 测试/主站调用超时 |
| `ADMIN_INIT_PASSWORD` | 空 | 可选：`init-admin` 指定的初始密码 |

部署：单二进制 + 一个数据文件；反向代理 TLS 可选。备份 `data/supply-hub.db` 与 `SUPPLY_ENCRYPTION_KEY`（密钥丢失则已存凭证不可解）。

---

## 11. 测试与验收

- 单元测试：`crypto`（加解密往返/错误密钥）、`auth`（RBAC、密码）、`usage`（delta 计算、回退/单位变化、汇总 SQL 的 tree/self）、`mainsite`（httptest 模拟主站：AddChannel 无 id → 回查、错误分类）、`channel`（测试请求构造按模型/类型分派）；
- 集成测试：起一个 httptest 假主站，跑通「创建渠道 → 测试 → 推送 → 抄表 → 账单汇总」全链路；
- 验收清单：
  1. `init-admin` 生成超管可登录；
  2. 超管配主站连接并测试连接成功；
  3. 超管建一级、一级建二级；
  4. 二级建渠道、测试成功、提交主站成功，主站渠道可见；
  5. 主站产生用量后，下一轮拉取出现 delta 与日汇总，一级供应商“含下属”与“仅自身”结果正确；
  6. 编辑渠道 key 后状态回退，重测通过后可再次同步；
  7. 主站不可达时推送进入退避重试，恢复后自动成功；
  8. 修改主站 token 不影响已推送渠道，后续推送使用新 token。

---

## 12. 待定/后续版本

- 按模型明细账单（主站 `/api/log/`）；
- 价格、分成、结算与付款审批；
- 多主站/多环境；
- 推送后定期回调主站 `GET /api/channel/test/:id` 做健康复测；
- 供应商通知（邮件/Telegram）；
- PostgreSQL/MySQL 存储实现（DAO 接口已预留）。
