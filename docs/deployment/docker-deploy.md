# New API Docker 部署流程（源码构建）

本文是一份可重复执行的部署手册：在一台干净的 Linux 主机上，用 Docker Compose 从本仓库源码构建镜像并启动 New API，之后的版本更新、分支切换和回滚都走同一套流程。

首次落地环境：`15.204.202.237`（AlmaLinux 10.1，4 vCPU / 15 GiB RAM / 99 GB 磁盘），登录用户 `almalinux`（免密 sudo），部署分支 `main`。文中除主机名和分支名外都与环境无关，换机器或换分支只需改第 1 节的变量。

---

## 1. 部署参数

| 变量 | 本次取值 | 说明 |
| --- | --- | --- |
| 主机 | `15.204.202.237` | SSH 以本机公钥登录 |
| 登录用户 | `almalinux` | 需要免密 sudo；`root` 直连被禁用 |
| 部署目录 | `/opt/new-api` | 属主为登录用户 |
| 仓库 | `https://github.com/alltokenapi/new-api-ikunycj.git` | 公开仓库，HTTPS 匿名克隆 |
| 分支 | `main` | 发布分支，更新时可替换 |
| 应用端口 | `3000`（宿主机 → 容器 3000） | 生产建议改为仅监听 `127.0.0.1` 并由反向代理接入 |
| 镜像标签 | `new-api:current`（线上）/ `new-api:rollback`（上一版） | 回滚靠重打标签完成 |

目录结构（部署完成后）：

```
/opt/new-api/
├── .env                 # 服务器独有的密钥与连接参数，权限 600，绝不进 Git
├── docker-compose.yml   # 部署编排：从 ./src 构建应用 + PostgreSQL + Redis
├── src/                 # 本仓库的 Git 工作副本，构建上下文
├── data/                # 应用数据目录（挂载到容器 /data）
├── logs/                # 应用日志目录（挂载到容器 /app/logs）
└── build.log            # 最近一次镜像构建日志
```

---

## 2. 一次性初始化

### 2.1 检查主机底座

```bash
ssh almalinux@15.204.202.237 '
cat /etc/os-release | head -2
nproc; free -h | head -2; df -h / | tail -1
getenforce
uname -r
sudo -n true && echo sudo-nopasswd-ok
'
```

记录三件事，后面每一步都依赖它们：

- **SELinux 状态**：AlmaLinux 默认 `Enforcing`，所有 bind mount 必须带 `:z`，否则容器读写挂载目录会被拒绝。
- **运行中的内核版本**：Docker 的 bridge 网络需要 `xt_addrtype`、`br_netfilter` 等模块，它们在 `kernel-modules-extra` 包里，而该包只能装到**仓库里还存在的内核版本**上。如果运行的是旧内核、仓库里只有新内核的 `kernel-modules-extra`，必须重启到新内核（见 2.2）。
- **磁盘剩余空间**：一次完整源码构建（Bun 前端 ×2 + Go 后端 + 基础镜像）大约需要 8–10 GB 可用空间。

### 2.2 安装 Docker 与内核依赖

```bash
ssh almalinux@15.204.202.237 '
set -e
sudo dnf -y install dnf-plugins-core
sudo dnf config-manager addrepo --from-repofile=https://download.docker.com/linux/centos/docker-ce.repo \
  || sudo dnf config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo
sudo dnf -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo dnf -y install iptables-nft kernel-modules-extra
sudo systemctl enable docker
sudo usermod -aG docker almalinux
'
```

`iptables-nft` 提供 `/usr/sbin/iptables`，`kernel-modules-extra` 提供 bridge NAT 需要的内核模块。缺少任何一个，`dockerd` 都会在 `failed to register "bridge" driver` 处启动失败。

确认 `kernel-modules-extra` 装到了哪个内核，必要时重启：

```bash
ssh almalinux@15.204.202.237 '
echo "running: $(uname -r)"
rpm -q kernel-modules-extra
sudo grubby --default-kernel
'
```

若 `kernel-modules-extra` 的版本与 `uname -r` 不一致，而 `grubby --default-kernel` 已指向新内核，则重启：

```bash
ssh almalinux@15.204.202.237 'sudo systemctl reboot'
# 等待回来
until ssh -o ConnectTimeout=8 almalinux@15.204.202.237 'uname -r' 2>/dev/null; do sleep 10; done
```

旧内核仍保留为备用启动项，新内核异常时可在云控制台的网页终端里切回。

### 2.3 启动 Docker 并验证

```bash
ssh almalinux@15.204.202.237 '
sudo systemctl reset-failed docker.service || true
sudo systemctl start docker
systemctl is-active docker
docker version --format "server={{.Server.Version}}"
docker compose version
docker run --rm hello-world >/dev/null && echo container-runtime-ok
'
```

`usermod -aG docker` 只对**新建立的会话**生效：如果 `docker ps` 报 `permission denied while trying to connect to the docker API`，断开 SSH 重连即可，不要用 `sudo docker` 混用（会把镜像和构建缓存放到另一套上下文里）。

### 2.4 建立部署目录并克隆分支

```bash
ssh almalinux@15.204.202.237 '
set -e
command -v git >/dev/null || sudo dnf -y install git
sudo mkdir -p /opt/new-api
sudo chown "$(id -un):$(id -gn)" /opt/new-api
cd /opt/new-api && mkdir -p data logs
[ -d src/.git ] || git clone --branch main --single-branch \
  https://github.com/alltokenapi/new-api-ikunycj.git src
git -C src log -1 --format="HEAD %H %ci %s"
'
```

### 2.5 生成 `.env`

`.env` 只存在于服务器，不提交 Git，也不在环境之间复制。密钥用 `openssl rand` 现场生成：

```bash
ssh almalinux@15.204.202.237 '
cd /opt/new-api
[ -f .env ] && { echo ".env 已存在，跳过"; exit 0; }
cat > .env <<EOF
# New API deployment env — generated $(date -u +%Y-%m-%dT%H:%M:%SZ)
APP_IMAGE=new-api:current
APP_PORT=3000

POSTGRES_USER=newapi
POSTGRES_PASSWORD=$(openssl rand -hex 24)
POSTGRES_DB=new_api

REDIS_PASSWORD=$(openssl rand -hex 24)

SESSION_SECRET=$(openssl rand -hex 32)
CRYPTO_SECRET=$(openssl rand -hex 32)

TZ=Asia/Shanghai
NODE_NAME=new-api-node-1
EOF
chmod 600 .env
echo ".env created"
'
```

两个密钥的含义，换值会有副作用，确定后就不要再动：

- `SESSION_SECRET`：改了会让所有已登录会话失效；多实例部署必须共用同一个值。
- `CRYPTO_SECRET`：参与 HMAC 和缓存键计算，多实例之间同样必须一致。

### 2.6 写入 `docker-compose.yml`

把下面内容保存为 `/opt/new-api/docker-compose.yml`。应用服务从 `./src` 构建，PostgreSQL 和 Redis 用官方镜像，三者在同一个 bridge 网络里，数据走命名卷。

```yaml
name: new-api

services:
  new-api:
    build:
      context: ./src
      dockerfile: Dockerfile
    image: ${APP_IMAGE:-new-api:current}
    container_name: new-api
    restart: always
    command: --log-dir /app/logs
    ports:
      - "${APP_PORT:-3000}:3000"
    volumes:
      - ./data:/data:z
      - ./logs:/app/logs:z
    environment:
      - SQL_DSN=postgresql://${POSTGRES_USER}:${POSTGRES_PASSWORD}@postgres:5432/${POSTGRES_DB}
      - REDIS_CONN_STRING=redis://:${REDIS_PASSWORD}@redis:6379
      - SESSION_SECRET=${SESSION_SECRET}
      - CRYPTO_SECRET=${CRYPTO_SECRET}
      - TZ=${TZ:-Asia/Shanghai}
      - NODE_NAME=${NODE_NAME:-new-api-node-1}
      - MEMORY_CACHE_ENABLED=true
      - ERROR_LOG_ENABLED=true
      - BATCH_UPDATE_ENABLED=true
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy
    networks:
      - new-api-network
    healthcheck:
      test: ["CMD-SHELL", "wget -qO- http://localhost:3000/api/status >/dev/null || exit 1"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 60s

  postgres:
    image: postgres:15
    container_name: new-api-postgres
    restart: always
    environment:
      POSTGRES_USER: ${POSTGRES_USER}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      POSTGRES_DB: ${POSTGRES_DB}
      TZ: ${TZ:-Asia/Shanghai}
    volumes:
      - pg_data:/var/lib/postgresql/data
    networks:
      - new-api-network
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER} -d ${POSTGRES_DB}"]
      interval: 10s
      timeout: 5s
      retries: 6

  redis:
    image: redis:7-alpine
    container_name: new-api-redis
    restart: always
    command: ["redis-server", "--requirepass", "${REDIS_PASSWORD}", "--appendonly", "yes"]
    environment:
      - REDIS_PASSWORD=${REDIS_PASSWORD}
    volumes:
      - redis_data:/data
    networks:
      - new-api-network
    healthcheck:
      test: ["CMD-SHELL", "redis-cli -a $$REDIS_PASSWORD ping | grep -q PONG"]
      interval: 10s
      timeout: 5s
      retries: 6

volumes:
  pg_data:
  redis_data:

networks:
  new-api-network:
    driver: bridge
```

写完先做一次语法与变量展开检查：

```bash
ssh almalinux@15.204.202.237 'cd /opt/new-api && docker compose config --quiet && echo compose-config-ok'
```

几个容易写错的点：

- 挂载必须写 `:z`（SELinux 重打标签），`./data` 和 `./logs` 都要。
- healthcheck 的命令不要带 `\"` 和 `\s` 之类的转义，YAML 双引号标量里 `\s` 是非法转义，`docker compose config` 会直接报 `found unknown escape character`。
- `redis-cli -a $$REDIS_PASSWORD` 里的 `$$` 是 Compose 的转义写法，表示把 `$REDIS_PASSWORD` 留给容器内的 shell 展开。

---

## 3. 构建镜像并启动

版本号来自构建上下文里的 `VERSION` 文件：Dockerfile 用它注入 `common.Version`，最终出现在 `/api/status` 的 `version` 字段和 `X-New-Api-Version` 响应头里。按 `<分支>-<短 SHA>` 写入，线上就能一眼看出跑的是哪个提交。

```bash
ssh almalinux@15.204.202.237 '
set -e
cd /opt/new-api
echo "main-$(git -C src rev-parse --short HEAD)" > src/VERSION
cat src/VERSION
nohup bash -c "cd /opt/new-api && docker compose build --pull new-api" > build.log 2>&1 &
echo build-started
'
```

构建放后台跑，SSH 断开也不受影响。首次构建要拉 Bun、Go、Debian 三个基础镜像，并完整跑 `bun install` + 两份前端产物 + Go 编译，耗时较长；跟踪进度：

```bash
ssh almalinux@15.204.202.237 'tail -f /opt/new-api/build.log'
```

构建完成后启动全部服务（PostgreSQL 和 Redis 健康后应用才会起）：

```bash
ssh almalinux@15.204.202.237 '
cd /opt/new-api
docker compose up -d
docker compose ps
'
```

---

## 4. 验证清单

依次确认，任何一项不过就不要对外放流量：

```bash
ssh almalinux@15.204.202.237 '
cd /opt/new-api
echo "== 容器状态（期望 running / healthy，restarts 为 0）=="
docker compose ps
docker inspect new-api --format "status={{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}} restarts={{.RestartCount}}"

echo "== 本机状态接口（期望 success:true）=="
curl -fsS http://127.0.0.1:3000/api/status | head -c 200; echo

echo "== 运行版本（期望 main-<短 SHA>）=="
curl -sI http://127.0.0.1:3000/api/status | grep -i x-new-api-version

echo "== 数据库迁移是否落地 =="
docker compose exec -T postgres psql -U "$(grep ^POSTGRES_USER .env | cut -d= -f2)" \
  -d "$(grep ^POSTGRES_DB .env | cut -d= -f2)" -c "\dt" | head -20

echo "== 应用日志有无 error =="
docker compose logs --tail 50 new-api | grep -iE "error|fatal" | head -10
'
```

再从外网确认入口可用：

```bash
curl -sI http://15.204.202.237:3000/api/status | head -3
curl -s http://15.204.202.237:3000/ | grep -o '<title>[^<]*</title>'
```

### 首次初始化（创建管理员）

本版本**没有**内置的默认管理员账号，`users` 表初始为空，`/api/status` 里 `"setup":false` 表示尚未初始化。打开浏览器访问 `http://15.204.202.237:3000/setup`，按引导创建管理员：

- 用户名最长 12 个字符；
- 密码至少 8 个字符，两次输入须一致；
- 同一页还会让你选择「自用模式」和「演示站模式」开关，按实际用途选。

提交后 `"setup"` 变为 `true`，该接口不再接受第二次初始化。初始化完成后再确认注册、支付等对外开关符合预期，最后才把域名指过来。

> **抢注风险**：`/setup` 在完成前对任何能访问到该端口的人都开放。如果应用已经监听公网（本次部署即 `0.0.0.0:3000`），要么立刻完成初始化，要么先按第 8 节把端口收回 `127.0.0.1` 再通过 SSH 隧道初始化：
>
> ```bash
> ssh -L 3000:127.0.0.1:3000 almalinux@15.204.202.237
> # 然后本机浏览器打开 http://127.0.0.1:3000/setup
> ```

### 重启后自动恢复

`docker.service` 已 `enable`，三个容器的重启策略都是 `always`，主机重启后会自动恢复。可以这样确认：

```bash
ssh almalinux@15.204.202.237 '
systemctl is-enabled docker
for c in new-api new-api-postgres new-api-redis; do
  printf "%-18s " $c; docker inspect $c --format "{{.HostConfig.RestartPolicy.Name}}"
done
'
```

---

## 5. 更新 / 切换分支

日常发布和换分支是同一套动作，差别只在 `BRANCH` 的取值。流程保证：先留回滚镜像 → 再构建 → 只重建应用服务，数据服务不动。

```bash
ssh almalinux@15.204.202.237 'bash -s' <<'EOF'
set -euo pipefail
BRANCH=main            # 换分支时改这里，例如 master
cd /opt/new-api

# 1. 还原构建期写过的 VERSION，避免切分支冲突
git -C src checkout -- VERSION

# 2. 取到目标分支最新提交，并确认本地与远端一致
git -C src fetch origin "$BRANCH"
git -C src checkout -B "$BRANCH" "origin/$BRANCH"
LOCAL=$(git -C src rev-parse HEAD)
REMOTE=$(git -C src ls-remote origin "refs/heads/$BRANCH" | cut -f1)
[ "$LOCAL" = "$REMOTE" ] || { echo "SHA 不一致 local=$LOCAL remote=$REMOTE"; exit 1; }
echo "release commit: $LOCAL"

# 3. 写入版本号
echo "$BRANCH-$(git -C src rev-parse --short HEAD)" > src/VERSION

# 4. 保留当前镜像作为回滚点
docker image inspect new-api:current >/dev/null 2>&1 && docker tag new-api:current new-api:rollback

# 5. 构建新镜像并只重建应用服务
docker compose build new-api
docker compose up -d --no-deps --force-recreate new-api

# 6. 等健康检查并复核
sleep 20
docker compose ps
curl -fsS http://127.0.0.1:3000/api/status >/dev/null && echo status-ok
curl -sI http://127.0.0.1:3000/api/status | grep -i x-new-api-version
EOF
```

跨分支更新还要额外注意两件事：

- **数据库结构**：New API 启动时会跑 `AutoMigrate`。从 `main` 切到功能更多的分支（如 `master`）会新增表和列；**回切时这些结构不会被删除**，但新分支独有的数据在旧代码里不可见。跨大版本切换前先备份数据库（见第 7 节）。
- **构建缓存**：改动只在前端或只在 Go 代码时，Docker 层缓存会显著缩短构建时间；若怀疑缓存污染，用 `docker compose build --no-cache new-api`。

---

## 6. 回滚

镜像级回滚，秒级生效，数据不动：

```bash
ssh almalinux@15.204.202.237 '
set -e
cd /opt/new-api
docker image inspect new-api:rollback >/dev/null
docker tag new-api:rollback new-api:current
docker compose up -d --no-deps --force-recreate new-api
sleep 15
docker compose ps
curl -sI http://127.0.0.1:3000/api/status | grep -i x-new-api-version
'
```

想退回某个具体提交（没有现成回滚镜像时），把第 5 节的 `git checkout -B "$BRANCH" "origin/$BRANCH"` 换成 `git -C src checkout <commit>`，其余步骤不变。

---

## 7. 日常运维命令

```bash
# 查看日志（应用 / 数据库 / 缓存）
docker compose logs -f --tail 200 new-api
docker compose logs --tail 100 postgres
docker compose logs --tail 100 redis

# 进容器排查
docker compose exec new-api sh
docker compose exec postgres psql -U newapi -d new_api

# 备份数据库（升级或跨分支切换前必做）
mkdir -p /opt/new-api/backup
docker compose exec -T postgres pg_dump -U newapi new_api \
  | gzip > /opt/new-api/backup/new_api-$(date +%Y%m%d-%H%M%S).sql.gz

# 恢复数据库
gunzip -c /opt/new-api/backup/<文件>.sql.gz \
  | docker compose exec -T postgres psql -U newapi -d new_api

# 重启单个服务（不动数据服务）
docker compose restart new-api

# 清理悬空镜像（保留 current 和 rollback）
docker image prune -f
```

---

## 8. 可选：反向代理与 HTTPS

对外正式服务时，把应用端口收回内网，再由反向代理接管 443。改 `.env`：

```dotenv
APP_PORT=127.0.0.1:3000
```

Compose 的 `ports` 写法 `"${APP_PORT}:3000"` 会展开成 `127.0.0.1:3000:3000`，容器只监听回环。然后用 Caddy 接入（自动签发证书）：

```caddyfile
your-domain.example.com {
    reverse_proxy 127.0.0.1:3000
    encode zstd gzip
}
```

流式接口（SSE）对缓冲敏感。用 Nginx/OpenResty 时需要关闭代理缓冲并放宽读超时：`proxy_buffering off;`、`proxy_read_timeout 600s;`、`proxy_http_version 1.1;`。

改成仅监听回环后，记得重建应用容器使端口映射生效：`docker compose up -d --no-deps --force-recreate new-api`。

---

## 9. 安全红线

- 不要把 `.env` 提交到 Git、放进镜像，或在不同环境之间复制同步。改 `.env` 任何字段都要明确授权，改完只记录文件元数据，不输出明文。
- 不要用 `docker compose down -v`：会连同 `pg_data`、`redis_data` 命名卷一起删除，等于删库。停服务用 `docker compose stop`，重建用 `up -d --force-recreate`。
- 更新时只重建 `new-api`（`--no-deps`），不要顺手重建或重装 PostgreSQL、Redis。
- 内存受限的小机器上禁止跑源码构建（前端 / Go / 多阶段镜像），改为在工作站构建、只上传产物。本机 15 GiB 内存可以直接在服务器构建。
- 构建产物和回滚镜像要留：`new-api:rollback` 在确认新版本稳定前不要清理。
- 对外暴露前确认已完成 `/setup` 初始化（否则任何人都能抢先创建管理员账号），并确认注册与支付开关符合预期。

---

## 附：本次落地记录（2026-12-07）

| 项 | 实测值 |
| --- | --- |
| 主机 / 系统 | `15.204.202.237`，AlmaLinux 10.1，内核 `6.12.0-264.24.1.el10_3`（重启后） |
| Docker / Compose | `29.10.1` / `v5.8.1` |
| 部署提交 | `main` @ `d9af54797a10fc312bd9d8bf74327a7ba422c8d9` |
| 运行版本号 | `X-New-Api-Version: main-d9af5479` |
| 镜像 | `new-api:current`，320 MB |
| 容器 | `new-api` / `new-api-postgres` / `new-api-redis`，均 healthy，restarts=0 |
| 数据库 | PostgreSQL 15，`AutoMigrate` 建表 31 张 |
| 入口 | `http://15.204.202.237:3000/api/status` → 200；首页标题 `New API` |
| 初始化状态 | `"setup": false` —— 需访问 `/setup` 创建管理员 |

本次过程中真实踩到并已写入流程的两个坑：

1. `dockerd` 启动失败 `failed to register "bridge" driver: iptables not found` → 装 `iptables-nft`。
2. 继续失败 `Extension addrtype revision 0 not supported` → 运行内核缺 `kernel-modules-extra`，而仓库只提供新内核的该包；重启到默认（新）内核后解决。

已按本文流程实跑验证过的环节：首次构建与启动、第 4 节全部验证项、第 5 节更新流程（同分支重建，`new-api:rollback` 正常生成）、第 6 节回滚流程（重打标签 + 仅重建应用容器，健康检查通过）。尚未实跑的是跨分支切换（如切到 `master`）：该分支代码量和依赖都更大，首次构建耗时更长，且 `AutoMigrate` 会新增表结构，按第 5 节末尾的提示先备份数据库。
