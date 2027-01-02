# API Supply Hub

独立的供应商与渠道管理站点：超级管理员 → 一级供应商 → 二级供应商；供应商自建渠道、测试连通后推送（提交）到 new-api 主站；账单从主站拉取渠道累计用量并汇总。

- 设计文档：[`docs/DESIGN.md`](docs/DESIGN.md)
- 后端：`backend/`（Go 1.25，Gin + GORM + SQLite，DAO 抽象在 `internal/model`、实现于 `internal/store/sqlite`）
- 前端：`web/`（React 18 + TypeScript + Vite）

## 一、后端

### 1. 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `PORT` | `3002` | 监听端口 |
| `DB_DSN` | `./data/supply-hub.db` | SQLite 文件路径 |
| `SUPPLY_ENCRYPTION_KEY` | **必填** | 64 位 hex（32 字节）。用于 AES-256-GCM 加密主站 token 与渠道 key；**未配置时拒绝保存凭证** |
| `USAGE_PULL_INTERVAL_SECONDS` | `300` | 用量拉取间隔（可在设置页覆盖） |
| `PUSH_RETRY_MAX` | `8` | 推送失败最大自动重试次数 |
| `PUSH_RETRY_BASE_SECONDS` | `60` | 指数退避基数（上限 30 分钟） |
| `HTTP_CLIENT_TIMEOUT_SECONDS` | `15` | 测试 / 调用主站超时 |
| `WEB_DIST` | 空 | 可选：前端 `web/dist` 路径，设置后由后端单进程托管前端（SPA 回退） |

生成密钥示例：

```bash
export SUPPLY_ENCRYPTION_KEY=$(openssl rand -hex 32)
```

### 2. 构建与初始化

```bash
cd backend
GOFLAGS=-mod=mod GOPROXY=off go build -o supply-hub ./cmd/supply-hub   # 离线可构建；联网时可去掉 GOFLAGS/GOPROXY
./supply-hub migrate                                                     # 可选：显式建表（serve 也会自动建表）
./supply-hub init-admin --username admin                                 # 生成超管，随机密码只打印一次
./supply-hub init-admin --username admin --password 'YourPass123!'       # 或指定密码
./supply-hub serve                                                       # 启动，默认 :3002
```

其它子命令/参数：`supply-hub serve`、`supply-hub init-admin --username --password --display`、`supply-hub migrate`。

### 3. 测试

```bash
cd backend
GOFLAGS=-mod=mod GOPROXY=off go test ./...
```

覆盖：加解密与密钥缺失拒绝、连通性测试请求分派（chat/embedding/rerank/image/responses、Anthropic/Gemini/Azure 头）、主站 4xx 不重试 / 5xx 重试、创建按名称回查幂等、抄表状态机（基线/增长/幂等/回退/单位变化/主站渠道消失）、调度器退避重试、端到端 API（建供应商树 → 建渠道 → 测试 → 推送 → 拉取用量 → 账单汇总 → 启停同步 → 删除同步）。

## 二、前端

```bash
cd web
npm install
npm run dev        # 开发模式 :5173，/api 代理到 http://127.0.0.1:3002
npm run build      # 产物在 web/dist
```

生产可二选一：
- 后端设置 `WEB_DIST=/absolute/path/to/new-api/supply_hub/web/dist` 后直接访问 `http://<host>:3002/`；
- 或用 Nginx 托管 `web/dist`，并把 `/api` 反代到后端端口。

## 三、使用流程

1. 超管登录 → 「设置 / 主站连接」填写 new-api 主站地址、管理员 ID（`New-Api-User`）、管理员 Access Token → 保存 → 测试连接（刷新 `quota_per_unit`）。
2. 「供应商」：超管创建一级供应商；一级供应商登录后创建二级供应商（或超管直接指定所属一级创建二级）。返回的初始密码只显示一次。
3. 供应商「渠道 / 新建渠道」：按 new-api 主站的渠道创建规则填写——支持主站全部渠道类型，字段随类型变化（如 Azure 的 Endpoint 与 API 版本、Vertex AI 的 Service Account JSON 与部署地区、AWS 的 AccessKey/Region、Advanced Custom 的路由配置等）；创建方式支持单 key、每行一个 key 批量创建（可开启以 key 前缀区分渠道名）、多 key 合并为一个渠道（random / polling）。Key 加密保存，页面只显示尾 4 位。编辑多 key 渠道时可选追加（append）或覆盖（replace）。
4. 点击「测试」做连通性测试（参照主站 `channel-test.go`：按模型/端点类型自动选择路径与请求体）。通过后「提交主站」入队，调度器约 15 秒内推送到主站，成功后渠道状态变为「已生效」。
5. 推送失败：网络错误/超时/5xx/429 自动指数退避重试（默认最多 8 次），4xx 与主站业务错误不自动重试并展示主站 message；可在渠道详情或行内操作中查看错误并手动重试。
6. 「账单」：后台每 5 分钟拉取主站 active 渠道的 `used_quota` 并做差入账。页面右上角有两个按钮：「刷新」仅重新读取本地已入库数据；「从主站拉取」立即调用主站接口拉取当前账号可见的 active 渠道用量（超管全部；一级为自身及下属；二级仅自身），仅已推送到主站并处于「已生效」状态的渠道会被拉取；主站未配置时会提示先到设置页完成主站连接。汇总支持按日/按渠道/按供应商、日期范围（UTC）、渠道筛选；一级与超管可用「仅自身」开关切换是否包含下属（默认含下属）。
7. 异常（回退/单位变化/主站渠道不存在）出现在「账单 / 异常记录」，可人工标记已处理。
8. **账单归属隔离**：账单（汇总、增量流水、异常、拉取）严格按渠道归属过滤——二级供应商只能看到自己渠道的账单，一级供应商只能看到自己及下属二级渠道的账单，其他供应商/渠道的账单数据一律不可见（后端强制校验，不依赖前端）。

## 四、安全与运维注意

- 不提交 `.env`、`backend/data/*.db` 等含密钥文件（见 `.gitignore`）；备份数据库时同时妥善保存 `SUPPLY_ENCRYPTION_KEY`，密钥丢失则已存凭证不可解密。
- 接口不返回 token/key 明文，只返回尾 4 位 hint；审计日志脱敏。
- 渠道名在同一归属下唯一；删除已生效渠道先同步删除主站、成功后再删本地记录。
- 一级供应商停用不影响其下级二级账号登录与操作。
