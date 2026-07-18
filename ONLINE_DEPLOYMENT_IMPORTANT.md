# 线上源码上传重要说明

> 以后上传或部署线上版本前，必须先阅读本文件，再执行操作。

## 服务器

- 腾讯云：`43.161.252.34`，用户 `root`
- 9929 美国服务器：`199.68.217.157`，用户 `root`

不要把服务器密码写入本文件、提交到仓库或打进源码包。需要连接时从用户当次提供的信息或安全凭据读取。

## 当前安全策略

- 默认只上传源码，不切换运行版本，不重启容器，不覆盖线上运行目录。
- 上传目录使用独立 release 目录，避免影响当前站点：
  - 腾讯云：`/root/source-uploads/newapi-prod-local/releases/<timestamp>`
  - 9929 美国服务器：`/root/source-uploads/newapi-prod-local/releases/<timestamp>`
- `current` 软链只指向最新上传源码目录，供以后部署时确认版本；修改该软链不影响正在运行的站点。
- 如需真正上线运行新版本，必须另行确认运行目录、备份、构建、容器切换和回滚方案。

## 上传包排除项

源码包应排除本地运行数据、依赖缓存、构建产物和本地密钥配置：

- `.git/`
- `.DS_Store`
- `.gocache/`
- `web/node_modules/`
- `web/dist/`
- `node_modules/`
- `logs-local*/`
- `logs-remote-test/`
- `mysql-data-local/`
- `data-local/`
- `data-remote-test/`
- `.env.local`
- `.env.remote.local`
- `tmp_host_db_tunnel.py`

保留 `.env.example`，方便服务器侧按需参考配置。

## 线上现状记录

### 腾讯云

- 发现运行容器：
  - `new-api`
  - `new-api-quantumnous`
  - `new-api-mysql`
  - 以及 Uptime Kuma、sub2api 等其他容器
- 发现项目/运行相关目录：
  - `/root/builds/`
  - `/opt/new-api-quantumnous-standalone/`
  - `/www/wwwroot/yfy-newapi.5imh.xyz/`
- 上传源码时不要覆盖这些目录。

### 9929 美国服务器

- 发现运行容器：
  - `new-api`
  - `new-api-mysql`
- 发现项目/运行相关目录：
  - `/root/yfy-newapi.5imh.xyz/`
  - `/root/newapi-runtime-backups/`
  - `/root/newapi-source-sync-backups/`
- 上传源码时不要覆盖这些目录。

## 上传后必须记录

每次上传后，在本文件追加：

- 上传时间
- 本地源码包路径
- SHA256
- 两台服务器的 release 目录
- 是否修改运行服务
- 验证结果

## 上传记录

### 2026-06-04 11:35 CST

- 本地源码包：`/tmp/newapi-prod-local-source-20260604-113525.tar.gz`
- SHA256：`3ea1f081a2612d95214394e6628e5d2d7cf1f8b5e382b6805a21adf1a0f938fd`
- 上传方式：SFTP 上传压缩包，远程校验 SHA256 后解压。
- 腾讯云 release 目录：`/root/source-uploads/newapi-prod-local/releases/20260604-113525`
- 9929 美国服务器 release 目录：`/root/source-uploads/newapi-prod-local/releases/20260604-113525`
- 当前软链：两台服务器均更新 `/root/source-uploads/newapi-prod-local/current` 指向本次 release。
- 是否修改运行服务：否。未覆盖线上运行目录，未重启 Docker 容器，未切换线上站点运行版本。
- 验证结果：
  - 两台服务器归档包 SHA256 均匹配。
  - 两台服务器 `current/ONLINE_DEPLOYMENT_IMPORTANT.md` 均存在。
  - 腾讯云运行容器保持运行：`new-api`、`new-api-quantumnous` 等。
  - 9929 美国服务器运行容器保持运行：`new-api`、`new-api-mysql`。
- 注意事项：
  - 本次只是上传源码 release，不是正式上线运行。
  - macOS `tar` 解压时会输出 `LIBARCHIVE.xattr.com.apple.provenance` 扩展属性警告，已确认不影响文件解压。
  - 后续真正部署运行前，必须先确认运行目录、备份当前容器/镜像/数据库配置，并准备回滚方案。

### 2026-06-04 15:37 CST

- 本地源码包：`/tmp/newapi-prod-local-source-20260604-153718.tar.gz`
- SHA256：`da45219c770737feba7ce9db307d8cde09d8f28216b1827dfbf6ea8b11af2fe4`
- 上传方式：SCP 上传压缩包，远程校验 SHA256 后解压。
- 腾讯云 release 目录：`/root/source-uploads/newapi-prod-local/releases/20260604-153718`
- 9929 美国服务器 release 目录：`/root/source-uploads/newapi-prod-local/releases/20260604-153718`
- 当前软链：两台服务器均更新 `/root/source-uploads/newapi-prod-local/current` 指向本次 release。
- 是否修改运行服务：否。未覆盖线上运行目录，未重启 Docker 容器，未切换线上站点运行版本。
- 验证结果：
  - 两台服务器归档包 SHA256 均匹配。
  - 两台服务器 `current/ONLINE_DEPLOYMENT_IMPORTANT.md` 均存在。
  - 腾讯云运行容器保持运行：`new-api`、`new-api-quantumnous`、`new-api-mysql` 等。
  - 9929 美国服务器运行容器保持运行：`new-api`、`new-api-mysql`。
- 本次源码包含的关键变更：
  - 取消公开访问 `/group-status`，保留 `/group-status-2`。
  - 修复本地 Docker 镜像缺少 CA 证书导致 HTTPS Uptime Kuma 数据拉取为空的问题。
  - Uptime Kuma 拉取失败时写入系统日志，避免静默空数据。
- 注意事项：
  - 本次只是上传源码 release，不是正式上线运行。
  - macOS `tar` 解压时会输出 `LIBARCHIVE.xattr.com.apple.provenance` 扩展属性警告，已确认不影响文件解压。
  - 后续真正部署运行前，必须先确认运行目录、备份当前容器/镜像/数据库配置，并准备回滚方案。

### 2026-06-04 16:33 CST

- 操作类型：正式上线运行新版本。
- 本地源码 release：`/root/source-uploads/newapi-prod-local/releases/20260604-153718`
- 本地构建镜像包：`/tmp/newapi-prod-local-release-20260604-153718-amd64.tar.gz`
- 镜像包 SHA256：`d766ddd3ffcb8b99471e10203868fe25dad2a27110d239062739eaeb298a74e9`
- 源码包 SHA256：`da45219c770737feba7ce9db307d8cde09d8f28216b1827dfbf6ea8b11af2fe4`
- 上线策略：
  - 本地用 `docker buildx build --platform linux/amd64` 构建镜像并导出 tar 包。
  - 上传镜像包到两台服务器 `/root/source-uploads/newapi-prod-local/images/`。
  - 服务器侧只执行 `docker load`、候选容器验证和应用容器短切换，不在线上长时间构建。
  - 不重启、不修改 MySQL、Uptime Kuma、Redis、Postgres 或其他站点容器。
- 腾讯云结果：
  - 服务器：`43.161.252.34`
  - 新正式镜像：`new-api:release-20260604-153718`
  - 正式容器：`new-api`
  - 旧容器备份名：`new-api-before-20260604-153718-162245`
  - 关键备份目录：
    - `/root/newapi-runtime-backups/formal-20260604-153718-image-162149`
    - `/root/newapi-runtime-backups/formal-20260604-153718-cutover-162245`
  - 运行方式：bridge 网络 `yfy-newapi5imhxyz_default`，端口 `127.0.0.1:3000->3000`。
  - 验证结果：
    - `/api/status`：200
    - `/group-status`：404
    - `/group-status-2`：200
    - `/api/uptime/status`：200，返回 Uptime 数据。
- 9929 美国服务器结果：
  - 服务器：`199.68.217.157`
  - 新正式镜像：`yfy-newapi-local:release-20260604-153718`
  - 正式容器：`new-api`
  - 旧容器备份名：`new-api-before-20260604-153718-163129`
  - 关键备份目录：
    - `/root/newapi-runtime-backups/formal-20260604-153718-image-162406`
    - `/root/newapi-runtime-backups/formal-20260604-153718-tunnel-candidate-162735`
    - `/root/newapi-runtime-backups/formal-20260604-153718-candidate-final-163040`
    - `/root/newapi-runtime-backups/formal-20260604-153718-cutover-163129`
  - 运行方式：host 网络，监听 `*:3000`。
  - 关键注意事项：
    - 美国服务器正式数据库连接依赖 `newapi-db-tunnel.service`。
    - 该服务通过 SSH 隧道监听 `127.0.0.1:3307`，转发到腾讯云 MySQL。
    - 上线前必须确认：
      - `systemctl is-active newapi-db-tunnel` 返回 `active`
      - `ss -ltnp | grep ':3307'` 能看到监听
      - `mysqladmin ping -h127.0.0.1 -P3307 ...` 可连通
    - 本次上线前发现该服务进程 active 但 3307 未监听，导致旧正式容器也出现数据库连接拒绝；已通过 `systemctl restart newapi-db-tunnel` 恢复。
    - 美国服务器启动较慢，因每次启动会通过跨服务器数据库隧道做迁移/索引检查；本次候选 ready 约 142 秒，正式切换 ready 约 90 秒。以后切换等待窗口至少保留 4 分钟。
  - 验证结果：
    - `/api/status`：200
    - `/group-status`：404
    - `/group-status-2`：200
    - `/api/group-status?days=7`：200，保持后台关闭公开分组监控时返回 `分组监控未开启`
    - `/api/uptime/status`：200，返回 Uptime 数据。
- 回滚方式：
  - 腾讯云：停止/删除当前 `new-api`，把 `new-api-before-20260604-153718-162245` 改名回 `new-api` 并启动。
  - 9929 美国服务器：停止/删除当前 `new-api`，把 `new-api-before-20260604-153718-163129` 改名回 `new-api` 并启动；回滚前同样先确认 `newapi-db-tunnel.service` active 且 `127.0.0.1:3307` 正常监听。
- 本次上线包含的关键变更：
  - 正式取消公开访问 `/group-status`，该路径返回 404。
  - 保留 `/group-status-2` 页面。
  - 修复 Docker 运行镜像缺少 CA 证书导致 HTTPS Uptime Kuma 拉取异常的问题。
  - Uptime Kuma 拉取失败时记录系统日志。
