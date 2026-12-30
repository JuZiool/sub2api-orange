# Sub2API Orange

Sub2API Orange 是基于 [Sub2API](https://github.com/Wei-Shaw/sub2api) 的自托管 AI API 网关，支持 OpenAI、Anthropic 和 Gemini 等接口。管理员统一接入上游账号，按分组管理模型、额度和计费。用户在客户端填写网关地址和本站签发的 API 密钥，无需持有上游凭据。

[Orange 功能](#orange-功能) · [全新安装](#全新安装) · [接入客户端](#接入客户端) · [更新镜像](#更新镜像) · [备份与回滚](#备份与回滚) · [迁移到新服务器](#迁移到新服务器) · [发布记录](https://github.com/JuZiool/sub2api-orange/releases)

## Orange 功能

| 想做什么 | 在哪里操作 |
| --- | --- |
| 配置分组兜底与聚合 | 在「API 密钥」设置兜底分组，或按优先级排列多个分组。主分组不支持目标模型或没有可用账号时，可切换到下一组。各组须同平台、同订阅类型，计费、订阅和组级限流按实际使用的分组执行。 |
| 排查首字延迟 | 在「使用记录」悬停或点击「首字」。采集完整的 OpenAI HTTP 流式记录会展示用户上传、网关处理、连接上游、上游上传、上游响应和首字返回六段耗时。 |
| 比较渠道表现 | 在「渠道状态」V2 按时段对比各分组的成功率、缓存命中率和平均首字耗时。 |
| 检测模型回答 | 在「账号管理」用自定义提示词测试单个账号，或在「降智检测设置」按分组定时提问、核对答案。 |
| 减少上传流量 | 在「账号管理」为 OpenAI 或 Anthropic 的 API Key 账号按接口设置[请求压缩与流式上传](#大请求处理)。 |
| 核算分组成本 | 管理员在「分组管理」设置上游成本倍率、查看利润，在「费用计算」试算上游充值金额。试算不会修改实际倍率。 |
| 查看用量排行 | 「Token 排行」可按今日、本周、本月查看用户榜和模型榜。用户邮箱已脱敏，不展示费用。 |
| 在线绘图 | 「无限画布」使用本人的密钥生成、编辑图片，按网关规则计费。作品仅保存在当前浏览器和域名下，请及时导出。 |
| 发放拼手气红包 | 管理员在「兑换码」生成多人可领的红包码，每个账号限领一份。也可允许用户用余额发红包，并设置金额和份数上限。 |

管理员可在 **系统设置 → 功能开关 → Orange 功能开关** 分别开放 Token 排行榜和无限画布，切换后立即保存。

## Docker Compose 部署（推荐）

### 全新安装

准备一台 Linux 服务器，安装 Bash、curl、OpenSSL、Docker Engine 和 Docker Compose v2。当前用户需要能访问 Docker 并写入部署目录。完整发布提供 `linux/amd64` 和 `linux/arm64` 镜像，精简发布仅提供 `linux/amd64`。

以下命令将 Orange 安装到 `/opt/sub2api-orange`，请确保该目录为空。已有部署请直接[更新镜像](#更新镜像)或[迁移到新服务器](#迁移到新服务器)，不要重新初始化。

```bash
mkdir -p /opt/sub2api-orange && cd /opt/sub2api-orange &&
  curl -fsSL https://raw.githubusercontent.com/JuZiool/sub2api-orange/main/deploy/to-install.sh -o to-install.sh &&
  bash to-install.sh --mode 1
```

按提示设置端口（默认 `8080`）、管理员邮箱和初始密码（8–72 字节）。[安装脚本](deploy/to-install.sh)会生成 `.env` 和密钥，启动应用、PostgreSQL 和 Redis，并等待三个容器及 `/health` 通过检查。请妥善保管 `.env`，不要提交到 Git。

邮箱或密码留空时，应用会在首次启动时随机生成对应凭据。请在**本机**查看并妥善保存，不要分享日志：

```bash
docker compose --env-file .env -f docker-compose.local.yml -f docker-compose.ghcr.yml \
  logs sub2api | grep 'Generated admin'
```

安装完成后，在服务器本机访问 `http://127.0.0.1:8080`，或执行 `curl -fsS http://127.0.0.1:8080/health` 检查服务状态。如果更改过端口，请将示例中的 `8080` 替换为实际端口。

> 默认绑定 `0.0.0.0`。请限制公网访问并通过 HTTPS 对外服务。反向代理直接运行在宿主机上时，可将 `.env` 中的 `BIND_HOST` 改为 `127.0.0.1` 并重建应用容器。不要将 PostgreSQL 和 Redis 暴露到公网。详见[反向代理与入口安全](deploy/EDGE_SECURITY.md)。

### 接入客户端

1. 管理员在「分组管理」创建或选择分组，在「账号管理」添加上游账号并关联该分组，测试目标模型能否正常回答。
2. 用户在「API 密钥」创建密钥，选择有权使用的分组。客户端应填写这把**本站密钥**，而不是上游账号的密钥。
3. 以 OpenAI 兼容客户端为例，将 Base URL 设为 `https://你的域名/v1`。在服务器本机可先用以下命令查询该密钥的模型列表：

```bash
read -rsp '本站 API 密钥: ' ORANGE_API_KEY; echo
printf 'Authorization: Bearer %s\n' "$ORANGE_API_KEY" | curl -fsS -H @- http://127.0.0.1:8080/v1/models
unset ORANGE_API_KEY
```

能查到模型列表，说明网关接受了这把密钥。要确认上游可用，请在客户端选择列表中的模型发送一条短消息，再到「使用记录」核对耗时和费用。若首次响应较慢，点击「首字」查看明细：**本站首字 = 转发前耗时 + 表中首字**，可据此区分上传、排队和上游等待时间。

### 大请求处理

**请求压缩和流式上传（按账号配置）**

1. 编辑或测试 API Key 账号，展开「上游请求压缩」，选择出站接口：OpenAI 的 Responses、Chat Completions 或 Anthropic 的 Messages。
2. 选择自动、Zstd 或 Gzip，点击「应用策略」。兼容性测试可选，可能产生上游费用。
3. 如需边压缩边上传，另行启用「大请求流式上传」。仅当请求体为 4–64 MiB 且首段压缩收益足够时才使用流式上传。直接启用不会发测试请求，但上游不兼容时当前请求可能失败。

**请求体共享（默认开启）**

流式 HTTP Responses 可在同一次请求内复用未变化的长片段，减少内存占用，不跨请求共享。原文和转发体均不小于 512 KiB，且至少一半转发内容可复用时才生效。

要关闭此优化，在 `.env` 设置 `GATEWAY_RESPONSES_BODY_SHARING=false`，确认 [Compose 配置](deploy/docker-compose.local.yml)已传入该变量，再重建应用容器。此开关不控制压缩或流式上传。

## 更新镜像

以下命令均在**原部署目录**执行。交互终端运行 `bash to-install.sh` 可打开操作菜单；自动化任务请显式指定操作，无终端且未指定操作时默认全新安装。

```bash
cd /opt/sub2api-orange && bash to-install.sh update
```

脚本默认先备份，再拉取 `.env` 中 `SUB2API_IMAGE` 指定的镜像（未设置时为 `ghcr.io/juziool/sub2api-orange:latest`），重建应用容器并检查健康状态。拉取失败不会重建应用；重建或健康检查失败时，脚本会尝试恢复已保留的旧镜像。

Orange 在上游版本号后追加修订号。例如，`0.2.33-6` 表示基于上游 `0.2.33` 的第 6 个 Orange 修订版。Git 标签是 `v0.2.33-6`，镜像标签则**不带 `v`**。请从[发布记录](https://github.com/JuZiool/sub2api-orange/releases)选择已发布的版本；[源码版本](backend/cmd/server/VERSION)不一定对应已推送的镜像。

```bash
# 示例：仅本次更新指定版本
bash to-install.sh update --image ghcr.io/juziool/sub2api-orange:0.2.33-6
```

- **长期固定版本**：生产环境建议用版本标签或 digest 固定镜像。在 `.env` 设置完整镜像名，例如 `SUB2API_IMAGE=ghcr.io/juziool/sub2api-orange:0.2.33-6`，再运行 `bash to-install.sh update`。更新时传入 `--image` 不会改写 `.env`。
- **使用本地镜像**：在 `update --image` 命令末尾加 `--no-pull`，前提是本地已有该镜像。
- **旧部署升级**：`update` 不会刷新安装脚本或 Compose 文件。使用新版环境变量前，请对照[环境变量模板](deploy/.env.example)和[本地目录版 Compose](deploy/docker-compose.local.yml)补齐配置，保留原有密钥和自定义项。

## 备份与回滚

| 操作 | 在部署目录执行 |
| --- | --- |
| 检查 Compose、三个容器和 `/health` | `bash to-install.sh health` |
| 查看容器状态 | `docker compose --env-file .env -f docker-compose.local.yml -f docker-compose.ghcr.yml ps` |
| 跟踪应用日志 | `docker compose --env-file .env -f docker-compose.local.yml -f docker-compose.ghcr.yml logs -f sub2api` |
| 创建基础备份 | `bash to-install.sh backup` |
| 回滚应用镜像 | `bash to-install.sh rollback` |

备份默认保存在 `backups/<时间戳>/`，包含 PostgreSQL 逻辑备份 `postgres.sql.gz`、应用数据 `data.tar.gz`、Redis 数据 `redis-data.tar.gz`、环境配置 `env`、`compose/` 和 `metadata.txt`。备份中包含密钥，请限制访问、保留异地副本并定期验证可恢复性。

**回滚镜像不会回滚数据库。** `rollback` 依赖 `.deploy-state.json` 中的回滚标签和本机保留的旧镜像。若新版本已执行不兼容的数据库迁移，需另行从升级前的备份恢复数据库。回滚后请核对 `.env` 中的镜像版本，避免下次更新时再次拉取不兼容的版本。

## 迁移到新服务器

以下步骤适用于安装脚本创建的本地目录部署。**不要直接复制运行中的数据库目录。** 跨 PostgreSQL 大版本或使用 Docker 命名卷时，请先规划数据导出和恢复；`--mode 2` 不会自动导入 SQL 备份。

1. 在旧服务器运行 `bash to-install.sh backup`，确认备份成功。核对两端 PostgreSQL 主版本和数据目录兼容性，再停止旧服务：

   ```bash
   docker compose --env-file .env -f docker-compose.local.yml -f docker-compose.ghcr.yml stop
   ```

2. 将 `.env`、`data/`、`postgres_data/`、`redis_data/`、`to-install.sh`、`docker-compose.local.yml` 和 `docker-compose.ghcr.yml` 复制到新服务器的部署目录，保留文件属主和权限。不要重新生成 `JWT_SECRET` 或 `TOTP_ENCRYPTION_KEY`。
3. 在新服务器的部署目录启动并验证服务，确认登录、数据和模型调用正常后再切换流量：

   ```bash
   bash to-install.sh --mode 2
   bash to-install.sh health
   ```

## 二进制部署（systemd）

不使用 Docker 时，请先准备 PostgreSQL 和 Redis，并确认最新 [Release](https://github.com/JuZiool/sub2api-orange/releases) 包含对应架构的二进制包。检查[二进制安装脚本](deploy/install.sh)后执行：

```bash
curl -fsSL https://raw.githubusercontent.com/JuZiool/sub2api-orange/main/deploy/install.sh -o install.sh &&
  sudo bash install.sh install
```

脚本会安装 `/opt/sub2api/sub2api` 并启动 `sub2api.service`。按终端提示打开网页向导，配置数据库、Redis 和管理员账号。Docker 部署请始终通过镜像更新，不要在容器内替换二进制文件。

## 项目与许可

更多部署资料：[部署文件说明](deploy/README.md) · [GHCR 镜像说明](deploy/DOCKER.md) · [配置示例](deploy/config.example.yaml)

Orange 基于 [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api) 开发，采用 [GNU LGPL v3](LICENSE) 或更高版本。接入上游服务前，请确认你有权使用和分发相应额度，并遵守服务商条款及当地法律法规。
