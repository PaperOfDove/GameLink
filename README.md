# Game Link（鸽链）

> 本文件是基础架构阶段的占位说明，完整中文 README 由 docs-draft / release-audit 任务编写并替换。

Game Link（鸽链）是一套面向小圈子自建的游戏联机端口映射工具：

- **Go QUIC 中继服务端**：单 UDP 端口（TLS 1.3 + QUIC DATAGRAM），房间内 TCP/UDP 中继；Docker / systemd 部署。
- **回环端口映射客户端核心**：成员本机使用 `127.77.x.y` 独立回环地址映射房主声明的服务，多网络同端口并行隔离。
- **Windows 单 exe 图形客户端**：暗色中文界面（Wails v2，`desktop/`，由 gui-dev 实现）。
- **邀请码**：`GLI1-...` 长字符串，内含服务端地址、证书指纹、网络标识、邀请密钥、有效期与校验和；256 位随机材料 + z-base-32 + 校验。

## 当前状态

基础架构（t1）已完成：共享协议与 Go 包（`pkg/*`）、配置模型、邀请码编解码、传输辅助与测试向量、server/client stub、可复现 Go 工具链脚本。服务端、客户端核心、图形界面、验证与文档正在并行开发。

**协议与接口契约见 [`docs/protocol.md`](docs/protocol.md)**——服务端、客户端核心、GUI、QA 与文档都以此为准。

## 目录速览

```text
pkg/zbase32    z-base-32 编解码
pkg/protocol   帧/消息/ID/错误码/密钥签名/数据报/重组器/限额
pkg/invite     邀请码编解码与校验
pkg/config     服务端/客户端/限速配置模型
pkg/transport  自签证书、固定指纹 TLS、TOFU、QUIC 参数
server/  cmd/gamelink-server   服务端（server-dev）
client/  cmd/gamelink-client   客户端核心（client-dev）
desktop/                       Windows 图形客户端（gui-dev）
docs/  tests/  scripts/  .github/（docs-dev 在后续阶段补齐）
```

## 构建与测试（Windows / PowerShell）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1   # 下载并校验固定版本 Go 1.27.5 到 .tools/go（被 .gitignore 忽略）
pwsh -NoProfile -File scripts/go.ps1 test ./...  # 运行全部测试
pwsh -NoProfile -File scripts/go.ps1 vet ./...   # 静态检查
pwsh -NoProfile -File scripts/go.ps1 build ./... # 构建全部包
pwsh -NoProfile -File scripts/check.ps1          # gofmt + vet + test + build 一键质量门
```

工具链、模块缓存与构建缓存都在 `.tools/` 内，不写入用户目录、不提交仓库。Linux/macOS/CI 使用 Go 1.27.5 直接执行同名 `go` 命令即可。详细命令、模块路径、目录职责与全部协议细节见 [`docs/protocol.md`](docs/protocol.md) 第 12 节。

## 说明

- 本仓库不包含任何真实服务器地址、域名、密钥、证书或个人路径；文档中的示例均为占位符或合成测试数据。
- 许可证、安全策略与完整使用/部署/安全文档待发布阶段补齐。
