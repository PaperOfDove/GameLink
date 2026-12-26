# Game Link（鸽链）发布清单与发布说明（v0.1.0 · 历史存档）

> **历史文档（v0.1.0；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文件是 Game Link v0.1.0 发布时的发布清单与发布说明原文，仅作历史记录保留。文中的版本号、产物哈希、测试计数、部署默认端口（Docker 443/udp + `cap_add`）与发布状态都是 **v0.1.0 当时的事实与记录，不适用于 v0.1.1，更不适用于 v0.2.4**。v0.2.3（已冻结并完成外部 Linux 复测）的发布说明、候选清单、任务书与验收报告归档于 [`release-v0.2.3.md`](release-v0.2.3.md)、[`release.md`](release.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)、[`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)；v0.2.2/v0.2.1/v0.2.0 发布说明归档于 [`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)；v0.1.1 的发布说明与完整清单归档于 [`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)；v0.1.0 最终验收记录见 [`final-acceptance.md`](final-acceptance.md)；v0.1.1 的 Linux 复测任务书见 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)（历史）。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。

> **版本**：`0.1.0`（协议版本 `1`，ALPN `gamelink/1`）　**发布日期**：2026-12-23　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是公开发布前的核对清单与发布说明：列出源码范围、预构建二进制的位置与校验值、构建/使用命令、QA 与回归结果、**未实跑边界**和发布检查表。使用、部署与安全细节以 [README](../README.md)、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)、[`security.md`](security.md) 为准。文中所有地址、域名、密钥、指纹均为占位符或合成数据。

## 1. 发布摘要

- **交付形态**：Go 模块 `github.com/game-link/game-link`（QUIC/UDP 单端口中继服务端 `gamelink-server`、回环端口映射客户端核心 `client` 与测试 CLI `gamelink-client`、共享协议包 `pkg/*`）＋ 独立 Go 模块的 Windows 单 exe 图形客户端 `desktop/`（Wails v2.17.4，内嵌 React/Vite 前端）＋ Docker / systemd 部署模板与中文文档。
- **测试结论**：独立 QA 报告 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) 总结论 **PASS**（验收项 1–10 全部通过）；t11 修复的两个客户端缺陷 F1/F2 及成员运行态竞态已由 t12 在最终代码状态上独立回归复验通过，**无遗留阻断缺陷**。t9 最终集成（architect）另行复跑根质量门、QA 套件两轮随机顺序、桌面质量门、重建单 exe 与真实二进制黑盒中继/踢人冒烟，全部通过，详见 [`final-acceptance.md`](final-acceptance.md)。未实跑项见第 5 节。
- **发布状态**：交付源码树已由 architect 在 t9 最终集成提交到 `main`（源码/交付树提交 `4f7a922`，随后由 docs 同步提交记录最终产物校验值与本报告；完整哈希以 `git log` 为准）。captain 已在发布提交上创建 `v0.1.0` 标签，并在本地 `dist/` 生成 `GameLink.exe`、源码归档与 `SHA256SUMS`；仓库当前未配置远端，**推送与 GitHub Release 上传由维护者执行**。`dist/` 被 `.gitignore` 忽略，**预构建 exe 作为 Release 附件单独上传，不提交进 git**。

组件版本字符串（以各自 `--help`/`version` 输出为准）：

| 组件 | 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.1.0 (protocol v1)` | 版本由 `-ldflags "-X main.version=..."` 注入；Dockerfile 默认 `VERSION=0.1.0` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 1.0.0 (协议版本 1)` | 客户端核心命令行版本字符串，协议 v1；不与 `gamelink-server` 版本号同步 |
| `GameLink.exe` | `ProductVersion`/`FileVersion 0.1.0`，`ProductName=Game Link（鸽链）` | Wails v2.17.4 构建；未签名 |
| 协议 | `ProtocolVersion=1`，`ALPN=gamelink/1` | 见 [`protocol.md`](protocol.md) |

## 2. 交付物清单

### 2.1 源码（版本库内）

- 根 Go 模块 `github.com/game-link/game-link`：`pkg/{zbase32,protocol,invite,config,transport}`、`server/`、`cmd/gamelink-server/`、`client/`、`cmd/gamelink-client/`、`tests/`、`scripts/`、`deploy/`、`docs/`、`README.md`、`LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、`.gitignore`、`.gitattributes`、`go.mod`、`go.sum`。
- 独立 module `desktop/`：`desktop/go.mod`、`desktop/go.sum`、`desktop/*.go`、`desktop/wails.json`、`desktop/scripts/*.ps1`、`desktop/frontend/`（`package.json`/`package-lock.json` 固定在仓库中）、`desktop/build/`（图标与 Windows 版本资源；需要跟踪，根 `.gitignore` 已改为只忽略 `/build/`）、`desktop/README.md`、`desktop/.gitignore`、`desktop/screenshots/mock-preview/`（6 张界面设计预览图，**非真实运行截图**）。
- 依赖固定：Go `1.27.5`、`github.com/quic-go/quic-go v0.67.0`；Wails CLI `v2.17.4`；前端依赖由 `desktop/frontend/package-lock.json` 锁定；容器基础镜像 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`。
- 不入库：任何构建产物、工具链、依赖目录、真实配置/证书/密钥/日志/运行数据（见 2.4）。

### 2.2 预构建 Windows 客户端（发布资产，不在 git 内）

| 项 | 值 |
|---|---|
| 发布资产 | `dist/GameLink.exe`（Windows x64 单文件；内嵌前端、字体与自定义图标；无安装器、无需随附 DLL 或资源目录） |
| Wails 原始输出 | `desktop/build/bin/GameLink.exe`（与 `dist/GameLink.exe` 内容一致；被 `.gitignore` 忽略） |
| 大小 | **15,242,752 字节**（约 14.54 MiB） |
| SHA-256 | `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`（大小写不敏感；t9 在提交 `4f7a922` 的干净工作区连续两次执行 `desktop/scripts/build.ps1` 得到同一哈希，`dist` 与 `desktop/build/bin` 两处实测一致） |
| 版本资源 | `ProductName=Game Link（鸽链）`、`ProductVersion`/`FileVersion=0.1.0`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`；多尺寸品牌图标已核对 |
| 签名 | **未签名**；首次运行可能触发 Windows SmartScreen「未知发布者」，请核对来源与上面的 SHA-256 后自行决定是否运行；公开发布前建议代码签名 |
| 运行要求 | Windows 10 2004 (build 19041) 及以上或 Windows 11 x64；Microsoft Edge WebView2 Runtime（Windows 11 通常自带）；普通用户权限，无需管理员 |
| 构建方式 | `pwsh -NoProfile -File desktop/scripts/build.ps1`（`wails build ... -trimpath`，Wails v2.17.4、Go 1.27.5、Node 22+）；最终发布资产由该脚本在提交 `4f7a922` 的干净工作区构建产出（t9 连续两次重建哈希一致） |
| 数据位置 | 默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`；可用 `GAMELINK_DATA_DIR` 覆盖）；`secrets.dat`（DPAPI 密文）、`config.json`、`state.json`、`desktop.json`；日志仅内存（≤500 条） |

校验命令：

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# 期望（t9 最终校验值）：e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90
```

```bash
sha256sum GameLink.exe
```

> 若你从源码重新构建 exe，Wails/Go 构建未必逐字节可复现：请以实际产物的 SHA-256 为准，并在发布说明中更新大小与校验值（若与上表不同，以 Release 页面和随附校验文件为准）。
>
> **t9 重建记录（哈希变化说明）**：t5 交付时的旧产物为 15,238,656 字节 / `3ad51344…16e30`（QA-REPORT §10.1 记录的是这个值）；t9 用 `desktop/scripts/build.ps1` 从同一源码树重建，在未提交的脏工作区得到 15,242,752 字节 / `78701030…59a7`，提交 `4f7a922` 后在干净工作区连续两次得到 **15,242,752 字节 / `e7cef248…f90`**，两次一致，作为最终发布校验值。重建前后前端 16 个内嵌文件、版本资源、图标与依赖版本一致；旧值不再作为发布校验值，QA-REPORT §10 保留了当时核对的历史记录，`tests/QA-REPORT.md` §11 已追加说明。

### 2.3 服务端与客户端 CLI（从源码构建；不随仓库分发预编译二进制）

仓库与 Release 附件默认**不包含**预编译的 `gamelink-server` / `gamelink-client` 二进制。请从对应提交的源码以 **`-trimpath`** 构建：

```bash
# Linux/macOS：服务端（静态、去符号、去构建机路径）
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.1.0" -o bin/gamelink-server ./cmd/gamelink-server
# 客户端测试 CLI
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
```

```powershell
# Windows：服务端交叉编译 Linux/amd64 与客户端 CLI（仓库脚本 scripts/go.ps1 会设置隔离工具链与缓存）
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.1.0" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
```

- **容器镜像**（Linux；本机未实跑，见第 5 节）：

  ```bash
  docker build --build-arg VERSION=0.1.0 -f deploy/Dockerfile -t gamelink-server:0.1.0 .
  ```

  镜像不推送公共 registry；按 [`deploy-docker.md`](deploy-docker.md) 用 compose 初始化与启动（`gamelink-server:local` 可改为你的本地标签）。CI 的 `docker` 作业只做构建验证。

- **构建卫生要求**：对外分发的 CLI 与服务端二进制一律加 `-trimpath`（服务端 Dockerfile、CI 的 `go` 作业、`desktop/scripts/build.ps1` 均已使用）。早前本机调试遗留、未加 `-trimpath` 的根目录 `gamelink-client.exe` 已删除且从未被 git 跟踪；本机残留的未裁剪 CLI 产物也已清理，t8 用 `-trimpath` 重建并扫描确认不含构建机路径/用户名标记（见 4.3）。请勿把本机临时构建产物打入发布包。

### 2.4 不进入发布包的内容

- 工具链与缓存：`.tools/`（Go、Wails CLI、模块/构建缓存、临时目录）、`.gocache/`、`.gopath/`。
- 依赖与前端产物：`node_modules/`、`desktop/frontend/dist/`、`desktop/frontend/wailsjs/`、`desktop/frontend/package.json.md5`、`desktop/build/bin/`、根 `dist/`（exe 另作 Release 附件上传）、`bin/`、`/build/`、`/release/`、`*.exe`、`*.syso` 等。
- 真实配置、证书、私钥、运行数据与日志：`server.json`、`client.json`、`config.json`、`state.json`、`desktop.json`、`secrets.dat`（DPAPI 密文）、`certs/`、`deploy/data/` 下生成物、`*.pem`、`*.key`、`*.crt`、`*.log`、`*.local.json`、`.env*` 等。
- 协作状态与本地环境：`.agent-teams/`、`.idea/`、`.vscode/`。
- 这些路径均由收紧后的 [`.gitignore`](../.gitignore) 与 [`desktop/.gitignore`](../desktop/.gitignore) 覆盖；`desktop/build/` 下需跟踪的 4 个打包资源（`appicon.png`、`windows/icon.ico`、`windows/info.json`、`windows/wails.exe.manifest`）不受忽略规则影响。

## 3. 构建、测试与运行命令

### 3.1 从干净检出复现（Windows）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1     # 固定 Go 1.27.5 到 .tools/go（SHA-256 校验）
pwsh -NoProfile -File scripts/check.ps1            # 根模块质量门：gofmt + vet + test + build
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-server.exe ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
pwsh -NoProfile -File desktop/scripts/check.ps1    # 桌面质量门：前端 typecheck + 50 项 vitest + vite build；Go gofmt + vet + test
pwsh -NoProfile -File desktop/scripts/build.ps1    # 重新构建 dist/GameLink.exe（会覆盖现有产物；哈希可能变化）
```

### 3.2 使用命令（详见对应文档）

- **Windows 客户端**：运行 `dist\GameLink.exe`（可选隔离数据目录：`$env:GAMELINK_DATA_DIR = "$env:TEMP\GameLink-smoke"`）。房主/成员流程与界面入口见 [README「Windows 单 exe 使用流程」](../README.md#windows-单-exe-使用流程) 与 [`desktop/README.md`](../desktop/README.md)。
- **服务端部署**：[`deploy-systemd.md`](deploy-systemd.md)（`gamelink-server init` → 安装 systemd 单元 → 防火墙只放行 UDP 端口 → `healthcheck`）或 [`deploy-docker.md`](deploy-docker.md)（`cd deploy && docker compose build` → `docker compose run --rm gamelink-server init` → `docker compose up -d`）。两种方式首次部署前请阅读文首「模板状态」并逐项验证。
- **客户端 CLI**：`gamelink-client --data-dir <目录> status|run|host add|host trust|host create|service add|invite new|member import|members list|member kick|room close|network rm ...`，完整命令、退出码与核心 Go API 见 [`development.md`](development.md) 第 5 节。
- **本地完整测试**：

```powershell
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v
```

### 3.3 QA 与回归结果（最终代码状态，均实际执行）

| 来源 | 结果 |
|---|---|
| t6 独立 QA（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §1–§8） | 验收项 (1)–(10) **PASS**；发现 F1/F2 两个客户端缺陷，均修复并转为常规回归；无遗留阻断缺陷 |
| t11 修复（`client/`） | F1：房主更正建房密钥后 `ConnectNetwork/WaitReady` 不再返回过期终态 `UNAUTHORIZED`；F2：新增 `Options.InviteInvalidGrace`（默认 15 秒，显式负值禁用；仅已有历史成员身份的自动恢复回退 `MEMBER_JOIN` 遇到 `INVITE_INVALID` 时按瞬态重试，耗尽后才终态；首次导入立即终态）；同时修复成员自动重连时 `host_online`/revision 运行态基线被较低 revision 快照覆盖的竞态；测试稳定性收紧 |
| t12 独立最终回归（QA-REPORT §10） | 在 t11 最终代码上 **PASS**：`scripts/check.ps1` exit 0；`tests` 28 个顶层测试 `-count=2 -shuffle=on` 两轮全过；`client` 45 个顶层测试、`cmd/gamelink-client` 5 个通过；`TestQA07` 5/5；`TestFindingF1/F2/F2b` 6/6；指定 10 项回归 10/10；`TestQA09` 扫描通过（`candidates=201 textScanned=191 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`，当时状态） |
| t8 发布审计（本节以下实测） | 见 4.3；新增 `LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、`docs/release.md` 与文档更新后重新运行质量门、QA09/QA10、`desktop/scripts/check.ps1` 与产物/裁剪构建扫描 |
| t9 最终集成（architect，见 [`final-acceptance.md`](final-acceptance.md)） | **PASS**：根 `scripts/check.ps1` exit 0（约 29.8 s）；`tests -count=2 -shuffle=on` exit 0（42.3 s）；`TestQA09/QA10` 通过；桌面 `check.ps1` exit 0（50 项 vitest + Go）；提交 `4f7a922` 干净工作区两次重建单 exe 哈希一致；真实二进制黑盒冒烟（init/run/healthcheck、建房、TCP+UDP 经 `127.77.0.1` 回显、踢人吊销）通过 |

## 4. 发布审计（t8）核对记录

### 4.1 发布文件

| 文件 | 状态 |
|---|---|
| [`LICENSE`](../LICENSE) | MIT License（Copyright (c) 2026 Game Link contributors） |
| [`SECURITY.md`](../SECURITY.md) | 支持版本（`0.1.x` / `main`）、GitHub 私密漏洞报告、范围内外、安全模型要点、处理流程；不含真实联系方式或凭据 |
| [`.gitignore`](../.gitignore) | 覆盖 `.tools/`、`.agent-teams/`、`/dist/`、`/build/`、`/bin/`、`/release/`、`*.exe`、`*.syso`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、`wailsjs/`、`package.json.md5`、`.env*`、真实配置/证书/密钥/状态/日志；根 `build/` 规则收紧为 `/build/`，`desktop/build/` 打包资源可被跟踪 |
| [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | 四个作业：`go`（Linux gofmt/vet/test + `-trimpath` 构建 server/CLI）、`race`（Linux `go test -race ./...`）、`desktop`（Windows 前端测试/构建 + 桌面 Go 检查 + `wails build ... -trimpath` + 上传未签名 CI 产物 7 天）、`docker`（仅构建镜像并运行 `version`，不推送）；顶层 `permissions: contents: read`，PR/推送触发并带并发取消；本地已用 PyYAML 解析检查结构，未在 GitHub 实跑 |
| [`docs/release.md`](release.md) | 本文件 |
| 文档同步 | README（发布版本、文档索引、CI、验证边界、许可证、`InviteInvalidGrace` 成员流程）、architecture（新增 §5.3 有限宽限语义）、development（CI 四作业、Go API `Options`、树、发布流程）、faq（错误表与 D3 的宽限语义）、security（链接 SECURITY/LICENSE/release）、`desktop/README.md`（由 GUI 工程师维护并已核对） |

### 4.2 部署示例占位符与静态审查

- QA10 静态审查（`tests/deploy_review_test.go`）通过：Dockerfile 逻辑指令/JSON 数组、`Dockerfile.dockerignore` 白名单、compose YAML（PyYAML 解析）加固项、systemd unit 段与指令、`server.example.json` 可加载性（占位公钥故意非法、**不可直接运行**；替换为真实公钥后校验通过）、`deploy/data/.gitignore`（`*` + `!.gitignore`）行为。
- 部署模板中无真实服务器地址、域名、密钥、证书、日志或个人路径；全部为占位符（`<YOUR_SERVER_IP>`、`relay.example.com`、`/etc/gamelink`、`/var/lib/gamelink`、`65532` 等）。
- 未在真实 Docker/systemd 实跑，见第 5 节。

### 4.3 t8 最终验证（写入发布文件后实测）

<!--T8-FINAL-RESULTS-->

所有命令均在完成 `LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、`.gitignore`、`docs/release.md` 与文档更新后的最终工作区执行（Windows 11、PowerShell 7、隔离工具链 Go 1.27.5、仓库脚本）：

| 命令（仓库根目录） | 结果 |
|---|---|
| `pwsh -NoProfile -File scripts/check.ps1`（根质量门） | **exit 0**（约 29.9 s）：`[ok] gofmt`、`[ok] go vet`；`client` ok（25.61 s）、`cmd/gamelink-client` ok（0.39 s）、`cmd/gamelink-server` ok（0.63 s）、`pkg/*` 全部 ok、`server` ok（16.66 s）、`tests` ok（21.85 s）；`[ok] go test`、`[ok] go build` |
| `pwsh -NoProfile -File desktop/scripts/check.ps1`（桌面质量门） | **exit 0**（约 15.4 s）：前端 typecheck、vitest 6 文件 50 项、vite build；桌面 Go `gofmt`/`vet`/`test` ok（约 2.59 s） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v` | **exit 0**（约 1.0 s）：`TestQA10_DeployManifestsStaticReview` 全部子项 PASS；`TestQA09_RepositoryHygieneAndSecretScan` **candidates=202、textScanned=192、binaryScanned=8、syntheticInviteVectorHits=3、distinctIPv4Seen=33**（全部为回环/未指定/RFC1918/RFC5737/占位地址；合成邀请码仅 3 处已知向量）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS（debug 日志、状态文件、客户端数据目录均无明文密钥/载荷） |
| `Get-FileHash dist/GameLink.exe, desktop/build/bin/GameLink.exe -Algorithm SHA256` | 两者均 **15,238,656 字节**、SHA-256 `3ad513446e2bade10393d7db783c0f29254e7716e4dde384b3313b5c09d16e30`；与本文 2.2、`README.md`、`docs/development.md`、`desktop/README.md` 一致 |
| 二进制本机标记扫描（ASCII 与 UTF-16LE；工作区名、本机用户名、用户目录/桌面工作目录标记） | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 命中 **0**；用 `scripts/go.ps1 build -trimpath -ldflags "-s -w"` 重新构建的服务端（8,270,848 字节，SHA-256 `fd50ff66b77b9b4089aca0a3a58161b5f3fc224b550f8da469ba280bfbe7a734`）与客户端 CLI（7,998,464 字节，SHA-256 `b788d217feab4cbeb2ffc24db043020677598095fa3c07c119067a15e860e9bd`）命中 **0**；版本输出分别为 `gamelink-server 0.1.0 (protocol v1)`、`gamelink-client 1.0.0 (协议版本 1)`。这两个 CLI 仅为本机核对用的临时构建，已删除，**不是发布资产** |
| 工作区交付物复查 | 仓库根仅有 `.gitattributes`、`.gitignore`、`go.mod`、`go.sum`、`LICENSE`、`README.md`、`SECURITY.md`（及目录），`*.exe` 计数 **0**；`git ls-files gamelink-client.exe dist desktop/build/bin desktop/frontend/node_modules .tools .agent-teams` 为空；`git status --ignored` 除工具链/依赖/协作目录外仅列出 `.tools/`、`dist/`、`desktop/build/bin/`、`desktop/frontend/dist/`。`.tools/bin` 只保留构建所需的 `wails.exe`；早前遗留的未裁剪 CLI 产物与 `.tools/tmp` 临时文件已清理 |
| `.gitignore` 与跟踪状态 | `git check-ignore` 核对：`.tools/go`、`dist/GameLink.exe`、`bin/gamelink-server`、`desktop/build/bin/GameLink.exe`、`desktop/frontend/node_modules/*`、`desktop/frontend/dist/*`、`wailsjs/*`、`package.json.md5`、`server.json`、`secrets.dat`、`deploy/data/server.json` 均被忽略；`desktop/build/{appicon.png,windows/icon.ico,windows/info.json,windows/wails.exe.manifest}`、`deploy/data/.gitignore`、`deploy/server.example.json`、`LICENSE`、`SECURITY.md`、CI 与本文件不被忽略 |
| 工作流文件解析 | PyYAML `safe_load` 通过：顶层键 `name/on/permissions/concurrency/jobs`，作业 `go`（6 步）、`race`（3 步）、`desktop`（8 步）、`docker`（3 步）；**仅本地解析，未在 GitHub 运行** |
| `tests/QA-REPORT.md` 最终性核对 | QA 已在 t12（2026-12-23 04:00–04:06）针对 t11 最终代码独立回归并追加 §9、§10；结论 **PASS**（见 3.3）。本文件与 README 引用的是含 t12 记录的最新版本，而非 t6 初版 |

> 本节 4.3 中 `GameLink.exe` 的 `3ad51344…16e30`（15,238,656 字节）以及服务端/客户端 CLI 的哈希是 t8 当时在本机核对的历史值：exe 已由 t9 在提交 `4f7a922` 的干净工作区重建为 15,242,752 字节 / `e7ce…f90`（见 §2.2 与 `final-acceptance.md`）；t8 的临时 CLI 二进制已删除，t9 独立重建的 CLI 哈希记录在 `final-acceptance.md`。QA 的测试结论来自同一源码状态，不受产物重建影响。

## 5. 未实跑边界（如实披露）

以下项目**没有**在当前交付环境中实际执行；相关文档均已标注，不得把它们当作已验证通过：

1. **真实 WebView2 桌面窗口**：`dist/GameLink.exe` 的启动、窗口渲染、鼠标点击驱动流程与真实运行截图未完成自动化验证（委派会话 CUA 应用审批不可用、root 侧 CUA 读取超时；通过 shell 启动未签名 exe 触发 SmartScreen，未绕过）。已完成的证据是：真实 `server` 进程 + 真实 `client.Manager` 经 `App` 绑定方法的 Go 集成测试（TOFU、建网、TCP/UDP 映射、邀请码轮换、第二客户端导入、经 `127.77.x.y` 的真实 TCP 回显中继约 24 KB、踢人、DPAPI 重启恢复与自动连接）以及 exe 构建、版本资源、图标、大小与 SHA-256 核对。**需人工在有桌面交互的环境按 `desktop/README.md` 2.2 启动复核**；`desktop/screenshots/mock-preview/` 是浏览器 TS Mock 界面设计预览，不是真实 exe 截图。
2. **Linux 专属属主保留测试**：`server/init_owner_unix_test.go`（root/普通用户分支、`fchown` 失败中止）在 Windows 上不编译，未实际执行；仅做了 `linux/amd64`、`linux/arm64`、`darwin/arm64` 交叉编译与 `GOOS=linux go vet`，并有平台无关的 `server/owner_test.go` 在 Windows 通过。CI 的 Linux `go test ./...` 会运行它们（尚未在 Actions 实跑）。
3. **Docker / systemd 部署运行**：本机无 Docker/Podman、无 systemd、WSL 无发行版，未执行 `docker build`、`docker compose run/up`、容器健康检查、`systemctl start`、SIGTERM 优雅停机实机验证。部署模板仅通过静态断言与 YAML 解析；特别是「非 root `65532` + 仅 `NET_BIND_SERVICE` 能力在 host 网络下绑定 443/udp」依赖真实 Docker 宿主机验证（compose 注释给出高位端口替代）。首次部署请按 [`deploy-docker.md`](deploy-docker.md) / [`deploy-systemd.md`](deploy-systemd.md) 逐项验证。
4. **GitHub Actions 实际运行**：`.github/workflows/ci.yml` 已通过本地 YAML 解析检查，但未在 GitHub 上执行过；CI 作业（含 `go test -race`、Docker 构建、Windows 桌面 CI 打包）的首次结果以 Actions 页面为准。
5. **`go test -race`**：当前 Windows 开发环境没有可用的 C 工具链，未在本机运行竞态检测；并发安全依靠锁设计、真实并发端到端测试与代码审查，CI 的 `race` 作业已配置。
6. **代码签名**：`GameLink.exe` 未做 Authenticode 签名；公开发布前建议签名并保留 SHA-256 校验值。

## 6. 已知限制与缺陷状态

- **缺陷**：QA 发现并已修复的 F1（更正建房密钥后旧终态错误残留）、F2（无状态服务端重启对账窗口内成员被误判邀请码被更换）与成员运行态 `host_online` 竞态均无遗留；t12 在最终代码上回归通过。详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §4、§9、§10。
- **非阻断观察**：QA §5 指出的遗留忽略产物 `gamelink-client.exe`（内嵌本机路径/用户名、未跟踪）已由 captain 删除；t8 清除了本机 `.tools` 中未裁剪的旧 CLI 构建产物，并用 `-trimpath` 重建验证（见 4.3）。CLI 不随仓库分发预编译二进制。
- **产品与设计限制**（完整列表见 [README「已知限制」](../README.md#已知限制) 与 [`security.md`](security.md) §7）：中继服务端可见明文中继内容（非 VPN/端到端加密）；单房主主体、无 2FA/多房主/成员加入审批/按成员服务 ACL；邀请码持有即凭证、过期不撤销既有成员；踢人只吊销设备、不重置邀请码，纯内存模式重启丢失墓碑，更换邀请码清空墓碑；UDP 不可靠（约 1160 字节以上分片，丢一片即整条丢弃）；仅 IPv4 回环映射；图形客户端仅 Windows；界面暂不提供关闭房间/删除网络/成员主动退出/编辑已有服务；桌面日志仅内存（≤500 条）；exe 未签名；无移动端、无自动更新器、无预编译 CLI 二进制。
- **客户端宽限语义**：`Options.InviteInvalidGrace`（默认 15 秒，显式负值禁用）只作用于已有历史成员身份在无状态服务端重启后的自动恢复回退路径，不改变首次导入/首次加入、`INVITE_EXPIRED`、`DEVICE_REVOKED`、被踢或房间关闭的即时语义；默认启用 `state_file` 的部署不受影响。详见 [`architecture.md`](architecture.md) §5.3 与 [`faq.md`](faq.md) D3。

## 7. 发布前检查表

| 检查项 | 结果 |
|---|---|
| 许可证（MIT）与版权行 | ✅ `LICENSE` |
| 安全策略与私密报告渠道 | ✅ `SECURITY.md`（GitHub 私密报告；无真实联系方式） |
| `.gitignore` 覆盖工具链、依赖、构建产物、真实配置/证书/密钥/日志；根 `build/` 不误伤 `desktop/build` 资源 | ✅ 见 4.1 与 4.3 的 `git check-ignore` / `git ls-files` 核对 |
| CI 工作流：Go 测试/vet、`-trimpath` 服务端与 CLI 构建、Windows 客户端构建；Docker 构建可选 | ✅ `.github/workflows/ci.yml`（YAML 解析通过；未在 GitHub 实跑） |
| 部署示例占位符核对与静态审查 | ✅ QA10（未实跑 Docker/systemd，已在文档标注） |
| README/docs 与实际命令、路径、功能一致 | ✅ t8 对照 `--help`/源码/`desktop/README.md` 逐项核对；见 4.3 |
| 复核 QA 报告与 t11/t12 最终结果；未解决缺陷列为限制 | ✅ t12 最终报告 PASS；无遗留阻断缺陷；非阻断/未实跑项已列于本文第 5、6 节与 README |
| 敏感信息审计：无真实服务器 IP/域名、建房密钥、邀请码、证书/私钥、日志、本机用户名/绝对路径；不提交依赖与工具链 | ✅ QA09 最终状态扫描 + t8 独立扫描（见 4.3）；仓库根无遗留 `*.exe`；忽略目录仅保留本地工具链与必要缓存 |
| 发布清单（源码、二进制位置、校验值、使用命令） | ✅ 本文第 2、3 节；exe 大小与 SHA-256 已重新核对 |
| 提交最终代码并打标签/上传 Release 附件（`dist/GameLink.exe` 作为资产、另附校验文件） | ✅ 交付源码树与校验值/验收报告已由 architect 在 t9 提交到 `main`（源码提交 `4f7a922` + docs 同步提交，哈希见 `git log`）；✅ captain 已创建 `v0.1.0` 标签并在本地 `dist/` 生成 `GameLink.exe`、源码归档与 `SHA256SUMS`；⏳ 仓库未配置远端，**推送与 GitHub Release 上传由维护者执行** |

> 发布打包建议：在最终提交上 `git archive` 生成源码包；把本次核对过 SHA-256 的 `dist/GameLink.exe` 作为 Release 附件单独上传，并附 `SHA256SUMS`（至少含 `GameLink.exe` 与源码包）。**不要**把 `.tools/`、`node_modules/`、`desktop/build/bin/`、`desktop/frontend/dist/`、`dist/` 目录本身、日志、真实配置/证书/密钥/状态或 `.agent-teams/` 打入源码包。若最终提交后重新构建了 exe，请把新的实际大小与 SHA-256 同步到 `README.md`、`docs/development.md`、`desktop/README.md` 与本文件。
