# syntax=docker/dockerfile:1
#
# Game Link（鸽链）中继服务端镜像 —— 多阶段构建。
#
# 运行镜像基于 distroless static（无 shell、仅 glibc 无关的静态二进制与最小 /etc/passwd），
# 以非 root 用户 65532:65532 运行；配合 `docker run --read-only` 或 compose 的
# `read_only: true` 可实现只读根文件系统。所有可写数据位于卷 /var/lib/gamelink：
#
#   /var/lib/gamelink/server.json            配置（gamelink-server init 生成）
#   /var/lib/gamelink/certs/server.crt.pem   自签名 TLS 证书（公开信息）
#   /var/lib/gamelink/certs/server.key.pem   私钥（0600，请勿提交/外传）
#   /var/lib/gamelink/data/state.json        网络/成员/角色/邀请记录哈希/隧道/封禁指纹元数据（v2，0600）
#
# 端口（Docker 默认配置）：
#   容器以非 root（65532）运行且不保留任何 Linux capability。宿主默认
#   net.ipv4.ip_unprivileged_port_start=1024 时，非 root 进程在 host 网络下无法绑定 443/udp，
#   因此 Docker 部署默认使用高位 UDP 端口 8443：初始化时显式把监听地址写入配置——
#     （在 deploy/ 目录）docker compose run --rm gamelink-server init --listen 0.0.0.0:8443
#   之后 `run`（本镜像默认 CMD）按配置中的 listen 启动；healthcheck 读取同一份配置，并以
#   其中 listen 推导出的本机地址（0.0.0.0:8443 → 127.0.0.1:8443）做固定指纹 TLS 探测。
#   二进制自身的 init 默认值仍是 0.0.0.0:443（原生/systemd 部署默认 443）；在容器里 init 时
#   不要省略 --listen 0.0.0.0:8443，否则配置会写成 443，非 root 的 run 将因权限不足而启动失败。
#
# 构建（在仓库根目录）：
#   docker build -f deploy/Dockerfile -t gamelink-server:local .
# 或在 deploy/ 目录：docker compose build
# 版本默认 0.2.6（稳定性补丁版本，协议仍为 gamelink/2、部署端口/加固语义不变；含可选 VLAN 能力与
# 失败响应帧交付加固：写出后有界等待对端确认，关闭 reason 追加 `; code=<API错误码>` 兜底），
# 可用 --build-arg VERSION=... 覆盖（经 -ldflags -X main.version 注入）。

# ---------- 构建阶段 ----------
FROM golang:1.27.5-alpine AS build

WORKDIR /src

# 仅复制根模块构建服务端所需的文件（不包含客户端、桌面端与测试资产）。
COPY go.mod go.sum ./
RUN go mod download

COPY pkg ./pkg
COPY server ./server
COPY cmd/gamelink-server ./cmd/gamelink-server

ARG VERSION=0.2.6
# 纯 Go 静态二进制（CGO_ENABLED=0）；-trimpath 去除本机路径；-s -w 去除符号表以缩小镜像。
ENV CGO_ENABLED=0 GOOS=linux
RUN go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/gamelink-server ./cmd/gamelink-server

# ---------- 运行阶段 ----------
FROM gcr.io/distroless/static-debian12:nonroot

# 非 root 用户（distroless nonroot = uid/gid 65532）；不要覆盖为 root。
USER 65532:65532
# 相对路径（server.json、certs/、data/）都相对于工作目录解析。
WORKDIR /var/lib/gamelink

COPY --from=build /out/gamelink-server /usr/local/bin/gamelink-server

# QUIC 只使用 UDP。EXPOSE 仅作镜像元数据说明（host 网络不靠它发布端口）：
# Docker 默认配置监听 0.0.0.0:8443/udp（由 init --listen 写入 server.json，run 与 healthcheck 均读取配置）。
EXPOSE 8443/udp

# 配置、证书、私钥与 state_file 都放在此卷（compose 中绑定 ./data）。
VOLUME ["/var/lib/gamelink"]

ENTRYPOINT ["/usr/local/bin/gamelink-server"]
CMD ["run"]

# distroless 没有 shell：healthcheck 用可执行文件的 exec 形式直接调用 built-in 探针
# （读取 /var/lib/gamelink/server.json，以配置证书指纹固定 TLS 连接由 listen 推导的本机地址；
#   Docker 默认配置 0.0.0.0:8443 → 探测 127.0.0.1:8443；发送 HELLO + PING）。
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/gamelink-server", "healthcheck"]
