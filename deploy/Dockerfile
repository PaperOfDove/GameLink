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
#   /var/lib/gamelink/data/state.json        房间/成员/邀请哈希/墓碑元数据（可选，0600）
#
# 构建（在仓库根目录）：
#   docker build -f deploy/Dockerfile -t gamelink-server:local .
# 或在 deploy/ 目录：docker compose build

# ---------- 构建阶段 ----------
FROM golang:1.27.5-alpine AS build

WORKDIR /src

# 仅复制根模块构建服务端所需的文件（不包含客户端、桌面端与测试资产）。
COPY go.mod go.sum ./
RUN go mod download

COPY pkg ./pkg
COPY server ./server
COPY cmd/gamelink-server ./cmd/gamelink-server

ARG VERSION=0.1.0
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

# QUIC 只使用 UDP；默认监听 0.0.0.0:443（可在配置中改为其他端口）。
EXPOSE 443/udp

# 配置、证书、私钥与 state_file 都放在此卷（compose 中绑定 ./data）。
VOLUME ["/var/lib/gamelink"]

ENTRYPOINT ["/usr/local/bin/gamelink-server"]
CMD ["run"]

# distroless 没有 shell：healthcheck 用可执行文件的 exec 形式直接调用 built-in 探针
# （以配置证书指纹固定 TLS 连接本机 QUIC，发送 HELLO + PING）。
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/gamelink-server", "healthcheck"]
