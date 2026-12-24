# Game Link（鸽链）发布清单与发布说明（v0.2.1）

> **当前版本**：`0.2.1`（补丁版本；协议 `gamelink/2`；服务端 `0.2.1`、桌面 `0.2.1`、客户端核心/CLI `2.0.1`）　**发布候选日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 v0.2.1 的发布清单与发布说明：列出补丁主题与修复、版本一致性与交付物范围、预构建 exe 校验值位置、构建/使用命令、已执行验证证据、**未实跑边界**、已知限制和发布前检查表。简版发布与升级指南见 [`release-v0.2.1.md`](release-v0.2.1.md)；最终集成验收报告见 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)；使用、部署与安全细节以 [README](../README.md)、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)、[`security.md`](security.md)、[`faq.md`](faq.md) 为准。文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成数据。
>
> **历史版本**：v0.2.0 的简版发布说明原文归档于 [`release-v0.2.0.md`](release-v0.2.0.md)（顶部加历史注记），最终验收报告原文归档于 [`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)，完整 Linux 复测任务书归档于 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)，独立 QA 基线原文归档于 [`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)。v0.1.1/v0.1.0 历史见 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`final-acceptance.md`](final-acceptance.md)、[`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)、[`server-test-agent-brief.md`](server-test-agent-brief.md)。这些历史文档中的版本号、哈希、验证结论与（v0.1.x 的）端口/邀请码/流程**不适用于 v0.2.1**。
>
> **发布状态（v0.2.1 候选就绪，2026-12-25）**：`t1`–`t4` 实现/重建/独立 QA、`t5` 文档更新与 **`t6 [release-v021]` 最终集成**（差异/版本/产物审查、最终快照质量门与回归复跑、`dist/` 旧 v0.2.0 产物清理、本报告写入并提交 `main`）均已完成；Windows 单 exe 候选由 `t3` 重建并经 `t4`/`t6` 只读复核。**最终发布冻结动作尚未完成，由 captain 在最终提交上执行**：annotated `v0.2.1` 标签、`dist/` 的 v0.2.1 源码归档（tar.gz/zip）与包含实际哈希的新 `SHA256SUMS`、可选 v0.2.1 复测交接说明、GitHub Release 附件/推送。本文不预填归档哈希，也不把待执行项写成已完成；`dist/` 当前仅有 v0.2.1 `GameLink.exe` 候选。真实 Linux 复测、`-race` 与真实 Windows 桌面人工复核仍未完成（见 §5）。

## 1. 发布摘要

### 1.1 补丁范围（协议与功能集不变）

v0.2.1 是 **v0.2.0 的补丁版本**：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2` 客户端密文、角色权限/数据平面/限额与端口方案（Docker **8443/udp**、systemd **443/udp**）均未变化；不新增命令或 UI 功能。修复三项 v0.2.0 Linux 复测定位的问题：

| 编号 | 类型 | 根因 | v0.2.1 修复与验证 |
|---|---|---|---|
| **LN-001** | 测试/文档不同步（非产品运行时故障） | 非 Windows 的测试回退文件密钥存储实现为 `GLFILE2`（`secrets.json`，0600，`file-test-fallback`，仅测试回退）；v0.2.0 QA 断言/扫描正则/日志与当前文档误写旧魔数 | QA 断言/正则/日志统一为 `GLFILE2`、新增 `TestQA09_SecretStoreMagicSync` 静态防漂移；QA 报告与 `docs/development.md`/`docs/security.md` 同步；Windows 生产仍严格 `GLDPAPI2`/`secrets.dat` 未放宽。真实 Linux 运行仍为 **NOT RUN**（仅静态核对+Linux 交叉编译） |
| **LN-002** | 客户端修复（产品行为） | 成员/管理员初始 `INVITE_LIST` 在 `WaitReady`/上线前未同步应用；重新打开或一次性 CLI `invite list` 可能返回空/不完整历史 | 初始列表在进入在线状态前同步并应用（重试、事件代次保护、关闭分类、角色变化主动重拉）；`Status.Invites` 读取时按当前角色二次过滤；`RefreshNetwork` 不再静默吞错（取消→`CANCELED`/超时→`TIMEOUT`）；CLI `invite list` 同步 `RefreshNetwork`；客户端/CLI **2.0.1**，桌面 exe 编入修复后的 client 2.0.1。真实 Manager 32 轮 + 真实 CLI 一次性 OS 子进程回归 PASS；桌面新增 `MemberInviteHistoryAtOnline` `-count=1`/`-count=10` PASS。可见范围/权限/邀请码格式不变 |
| **LN-003** | 测试夹具竞态（不改产品） | QA04 重启测试停机后立即重启，等待条件可被旧在线态提前满足，回显拨号撞上旧连接拆除/重连过渡而偶发 EOF；修复前 `-count=200` 本机复现 35 FAIL | 夹具新增 `restartWithClients` 确定性屏障（等所有重连客户端进入重连且旧在线态作废后才启动新服务端）并加强重启前快照/重启后 `Revision` 严格递增断言；两处 raw-only `restart()` 审计安全加注释。修复后 QA04 `-count=50`=50/50、`-count=200`=200/200 PASS；raw restart 各 10 轮 PASS；产品数据面未改 |

### 1.2 组件版本字符串（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.1 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.1 (protocol v2)` | `cmd/gamelink-server/main.go` `defaultVersion="0.2.1"`，`-X main.version` 覆盖保留（`t1` 实测 `-X main.version=9.9.9` 生效）；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.1`，`EXPOSE 8443/udp`、非 root、无 capability 语义未动；CI `docker` 作业 `--build-arg VERSION=0.2.1`；`server/deploy_test.go` 断言 `ARG VERSION=0.2.1` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)` | `client.ClientVersion="2.0.1"`（`t2`）；HELLO 上报协议 `2`、客户端版本 `2.0.1`；`--help` 标题随版本常量更新；协议常量仍 `ProtocolVersion=2`/ALPN `gamelink/2`/`DatagramVersion=2` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.1`，固定版本 `0.2.1.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端` | `desktop/wails.json` `productVersion=0.2.1`、`desktop/build/windows/info.json` 固定 `0.2.1.0`/`0804`/`0409` 均 `0.2.1`、前端 `package.json`/`package-lock.json` `0.2.1`；Wails v2.17.4 构建，未签名；桌面生产逻辑未改，仅经本地 `replace` 编入修复后的 client 2.0.1 并更新版本元数据/重建 |

### 1.3 升级兼容性

- **v0.2.0→v0.2.1 兼容（补丁升级）**：服务端（Docker 镜像或 systemd 二进制）与所有客户端（`GameLink.exe`、CLI 2.0.1）一起替换到 0.2.1，**保留** v2 配置、证书/私钥、`state_file` 与客户端数据（`GLDPAPI2`/v2 不变）。无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。Docker 默认仍 8443/udp、systemd 仍 443/udp。详见 [`release-v0.2.1.md`](release-v0.2.1.md) §2.1、[`deploy-docker.md`](deploy-docker.md) 第 10.3 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节。
- **v0.1.x 不兼容（同 v0.2.0 要求）**：协议、邀请码、配置/状态与密钥容器在 v0.2.0 起已更换；旧 v1 数据/`GLI1`/旧密钥与证书不迁移，必须备份归档 → 用 v0.2.1 **全新 `init`** → 清空旧客户端数据 → 重新固定新指纹/建网/分发 `GLI2` 邀请码。详见 [`release-v0.2.1.md`](release-v0.2.1.md) §2.2、[README「从 v0.1.x 升级」](../README.md#从-v01x-升级到-v021不兼容全新初始化) 与历史 [`release-v0.2.0.md`](release-v0.2.0.md) 兼容矩阵。

## 2. 交付物清单

### 2.1 源码（版本库内）

- 根 Go 模块 `github.com/game-link/game-link`：`cmd/gamelink-server`（0.2.1 默认版本）、`cmd/gamelink-client`、`pkg/*`（协议 v2 未改）、`server/`（逻辑未变；版本/测试断言同步）、`client/`（LN-002 修复 + 5 个回归测试）、`tests/`（LN-001/LN-003 修复、版本/部署断言同步、新增 `qa_ln002_invite_sync_test.go`；`QA-REPORT.md` 更新、`QA-REPORT-v0.2.0.md` 归档）、`deploy/`（Dockerfile 版本参数同步；compose/systemd/示例配置未改）、`.github/workflows/ci.yml`（Docker 构建参数 0.2.1）。
- 独立 module `desktop/`：`desktop/*.go`（未改生产逻辑；新增 `invite_sync_ln002_test.go`）、`desktop/wails.json`、`desktop/build/windows/info.json`、`desktop/frontend/package.json`、`package-lock.json` 升至 `0.2.1`；`desktop/README.md`（由桌面工程师维护，已更新 0.2.1 版本/大小/SHA/PE、§1.7 LN-002 根因/修复/测试、§5/§6/§7 与边界）。
- 根文档（`t5` 与 `t6` 收尾交付）：[`README.md`](../README.md)、[`SECURITY.md`](../SECURITY.md)、[`docs/architecture.md`](architecture.md)、[`docs/development.md`](development.md)、[`docs/security.md`](security.md)、[`docs/faq.md`](faq.md)、[`docs/deploy-docker.md`](deploy-docker.md)、[`docs/deploy-systemd.md`](deploy-systemd.md)、[`docs/release.md`](release.md)（本题）、新增 [`docs/release-v0.2.1.md`](release-v0.2.1.md)、新增 [`docs/server-retest-v0.2.1.md`](server-retest-v0.2.1.md)、新增 [`docs/final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)（`t6` 最终集成验收报告）；[`docs/release-v0.2.0.md`](release-v0.2.0.md)、[`docs/final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`docs/server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 顶部加历史注记并保留原文。
- 未由文档任务改动：`docs/protocol.md`、`docs/protocol-v2-notes.md`（协议未变）、`docs/client-v2-api.md`（client-dev 维护）、`desktop/README.md`（gui-dev 维护）、`tests/QA-REPORT.md`/`tests/`（QA 维护）、实现/部署文件、`dist/`。历史 v0.1.x 归档与 `tests/QA-REPORT-v0.2.0.md` 保留原文。

### 2.2 预构建 Windows 客户端（发布资产，不在 git 内）

| 项 | v0.2.1 值 |
|---|---|
| 发布候选 | `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`，同哈希同 mtime `2026-12-25 02:48:18`）；`t3` 用 `desktop/scripts/build.ps1` 重建并覆盖；`t4` 只读复核一致（未重建/未启动）；`t6` 再次只读核对大小/SHA-256/PE/未签名/字节一致，并确认 exe 晚于全部构建输入、`t6` 未重建 |
| 大小 / SHA-256（候选） | **15,794,176 字节 / 约 15.06 MB**；SHA-256 **`e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`** |
| 版本资源 | `FileVersion`/`ProductVersion=0.2.1`（固定 `0.2.1.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`；`desktop/wails.json`/`info.json`/`package.json`/`package-lock.json` 均为 `0.2.1`；未签名 |
| 前端产物 | 生产 `desktop/frontend/dist/assets/index-C1s5QWEs.js` 361,582 字节（gzip 约 112.13 kB）、`index-P2BV8vfw.css` 92,024 字节；`t6` 复跑 `desktop/scripts/check.ps1` 的 vite 重建输出同名同大小，与 exe 构建时记录一致；含「不兼容 v0.2.1」1 处、无「不兼容 v0.2.0」、无 mock 演示标记；单文件内嵌前端与图标，无安装器/DLL/资源目录 |
| 校验值位置 | ① **最终权威**：Release 随附的 `SHA256SUMS`（应同时含 `GameLink.exe` 与 v0.2.1 源码归档）；② 本节与 [`release-v0.2.1.md`](release-v0.2.1.md) §3、[`README.md`](../README.md) 的发布候选值；③ [`docs/development.md`](development.md) §6 与 `desktop/README.md` 记录同一候选值；④ 实际文件 `Get-FileHash`/`sha256sum` |
| 历史哈希（**不适用 v0.2.1**） | v0.2.0：15,782,400 字节 / `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`（PE `0.2.0`/`0.2.0.0`）；v0.1.1：15,242,752 字节 / `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`；v0.1.0：15,242,752 字节 / `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`。仅历史记录 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.2.1 发布候选值：e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434
(Get-Item .\dist\GameLink.exe).Length
# v0.2.1 发布候选值：15794176
```

> 若发布流程或维护者重新执行 `wails build`，产物未必逐字节可复现；以新实际产物与随附 `SHA256SUMS` 为准，并同步更新 `README.md`、`docs/development.md`、`docs/release-v0.2.1.md`、本文件与 `desktop/README.md`。**不要**将 v0.2.0 旧哈希（`ab228e5b…`）用于校验 v0.2.1 exe。

### 2.3 服务端、客户端 CLI 与容器镜像（从源码构建；仓库不随附预编译二进制）

```bash
# Linux/macOS：服务端（静态、去符号、去构建机路径）与客户端 CLI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.1" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version     # 期望：gamelink-server 0.2.1 (protocol v2)
./bin/gamelink-client --version   # 期望：gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)
```

```powershell
# Windows：交叉编译 Linux/amd64 服务端与客户端 CLI（scripts/go.ps1 设置隔离工具链与缓存）
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.2.1" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client-linux-amd64 ./cmd/gamelink-client
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

- **容器镜像**（Linux 实机未跑，仅静态审查与 CI 配置）：`docker build --build-arg VERSION=0.2.1 -f deploy/Dockerfile -t gamelink-server:0.2.1 .`（Dockerfile 默认 `ARG VERSION=0.2.1`，compose build 无需额外参数；模板仍默认 host 网络、只读根、非 root `65532:65532`、`cap_drop: [ALL]`、无 `cap_add`、`8443/udp`）；`docker run --rm gamelink-server:0.2.1 version` 期望 `gamelink-server 0.2.1 (protocol v2)`。`t1` 未本地实跑 Docker/镜像，`t4` QA10 记录 `DOCKER-UNAVAILABLE`；由 Linux 复测 B 阶段确认。
- CI：`.github/workflows/ci.yml` 的 `docker` 作业使用 `--build-arg VERSION=0.2.1`；本地仅 YAML/静态断言，未在 GitHub Actions 实跑。

### 2.4 源码归档、exe 附件与 `SHA256SUMS`（最终由发布整合完成）

- **归档与校验以随附 `SHA256SUMS` 为准**：v0.2.1 源码归档（预期 `dist/game-link-v0.2.1-source.tar.gz` 与 `.zip`，顶层预期 `game-link-0.2.1/`，实际名称/大小以最终交付为准）由 **captain 在最终提交上用 `git archive` 生成并冻结**；`GameLink.exe` 作为 Release 附件单独上传并随附核验后的 `SHA256SUMS`。**本文件与其它会被打进源码归档的文档不内嵌归档自身的 SHA-256**（避免自引用）：归档哈希只存在于随附 `SHA256SUMS` 与 Release 页面，Linux 测试方按复测任务书用 `sha256sum -c SHA256SUMS` 校验。
- **截至 t6 交付时（冻结前）的 `dist/` 实际状态**：`dist/GameLink.exe` 是 `t3` 覆盖的新 v0.2.1 候选（15,794,176 字节 / `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` / PE `0.2.1`/`0.2.1.0`），`t4` 与 `t6` 只读复核与 `desktop/build/bin/GameLink.exe` 字节一致（同 mtime `2026-12-25 02:48:18`）。**`t6` 已删除 `dist/` 中旧 `game-link-v0.2.0-source.tar.gz`/`.zip`、`RETEST-HANDOFF-v0.2.0.md` 与旧 `SHA256SUMS`**（旧清单不反映新 exe，旧归档/旧交接不是 v0.2.1 交付物）；当前 `dist/` **仅保留 v0.2.1 `GameLink.exe` 候选**。**t6 按契约未生成 v0.2.1 源码归档、新版 `SHA256SUMS` 或 `RETEST-HANDOFF-v0.2.1.md`**，也未 tag/推送；这些由 captain 冻结时在最终提交上生成（见 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) 第 6 节）。**在 captain 生成前不得声称 v0.2.1 源码归档或新版 `SHA256SUMS` 已存在。**

### 2.5 不进入发布包的内容

`.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、根 `bin/`、旧 exe、真实配置/证书/私钥/状态/`secrets.*`/日志、实际运行数据卷、编辑器/OS 缓存。归档后由发布整合核对文件清单（`git ls-files` 受控文件 + 本批未跟踪新增文档/测试/归档 QA 报告；不含忽略产物）。`tests/QA-REPORT-v0.2.0.md`、`tests/qa_ln002_invite_sync_test.go`、`client/invite_sync_ln002_test.go`、`desktop/invite_sync_ln002_test.go` 应纳入最终归档。

## 3. 构建、测试与运行命令

### 3.1 从干净检出复现（Windows 开发机）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1   # 幂等；Go 1.27.5 到 .tools/go
pwsh -NoProfile -File scripts/check.ps1          # gofmt + vet + test + build；含 tests/
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on   # QA：36 顶层测试两轮乱序
pwsh -NoProfile -File desktop/scripts/check.ps1  # 前端 typecheck/vitest/vite build + 桌面 Go
pwsh -NoProfile -File desktop/scripts/build.ps1  # 可选：重建单 exe（产物哈希未必逐字节一致）
```

### 3.2 使用命令（详见对应文档）

- **Linux 复测/源码验证**：按 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 第 4 节 A1–A3 与 A4.4/A4.6，再按 B/C 做 Docker/systemd 抽检；旧 v0.2.0 的完整脚本见历史 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)（版本号替换为 0.2.1/2.0.1）。注意单机 Linux 的 CLI 合成指纹相同：同一网络内一个成员数据目录，多成员场景由 `tests/` 的合成注入覆盖。
- **Docker 部署/升级**：见 [`deploy-docker.md`](deploy-docker.md)（v0.2.0→v0.2.1 第 10.3 节；v0.1.x 全新初始化第 10.4 节）；端口 8443/udp，非 root/只读/无 capability。
- **systemd 部署/升级**：见 [`deploy-systemd.md`](deploy-systemd.md)（第 10.3/10.4 节）；端口 443/udp，专用 `gamelink` 用户 + `CAP_NET_BIND_SERVICE`。
- **Windows 客户端**：运行 `dist\GameLink.exe`（v0.2.1；建议隔离数据目录 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-portable'` 做人工复核）；首次/重启后核对「关于」`0.2.1` 与 LN-002 邀请记录完整性。使用流程与人工清单见 [README](../README.md) 与 [`desktop/README.md`](../desktop/README.md)。
- **从 v0.1.x 升级**：读 [`release-v0.2.1.md`](release-v0.2.1.md) §2.2；备份归档旧数据 → 用 v0.2.1 全新 `init` → 空状态启动 → 客户端清旧数据并重新加入 `GLI2` 码。**从 v0.2.0 升级不要这样做**，见 §1.3。
- **客户端 CLI（2.0.1）**：命令集与 v0.2.0 2.0.0 相同（`profile`/`host`/`network`/`member`/`invite`/`tunnel`/`preview`/`import`/`run` 等）；`invite list` 现在先同步刷新并返回完整可见历史（LN-002），同步失败按 `CANCELED`/`TIMEOUT` 等错误报告。完整用法见 [`development.md`](development.md) §5.2 与 `gamelink-client --help`。

### 3.3 已执行的验证证据（v0.2.1；Windows 开发机；命令/耗时/日志详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9）

| 来源 | 已执行并汇报的证据 | 边界/备注 |
|---|---|---|
| 服务端（`t1`） | `gofmt -l` 无输出；`go vet ./cmd/gamelink-server/... ./server/...` 通过；`scripts/go.ps1 test ./server/... ./cmd/gamelink-server/... -count=1` 通过（server 23.788s，cmd 2.476s）；临时构建运行 `version` 输出 `gamelink-server 0.2.1 (protocol v2)` 且 `-X main.version=9.9.9` 生效；Dockerfile `ARG VERSION=0.2.1`/`EXPOSE 8443/udp`/非 root 语义保持；`server/deploy_test.go` 断言通过 | 未本地实跑 Docker 镜像/容器或 GitHub Actions |
| 客户端（`t2`） | LN-002 修复；新增 5 个 client 回归 + 1 个真实 server/CLI 端到端回归；临时模拟旧顺序可确定性复现失败（`WaitReady` 早返回/`Invites=[]`），修复后重复 20 轮通过；子进程冒烟 6+6 次一次性 `invite list` 全部完整；测试/构建/vet/gofmt/Linux 交叉编译均通过；client/CLI `2.0.1` | 本地无 gcc/CGO 未跑 `-race`；测试夹具为多次一次性重连放宽测试服务端按 IP 接入/连接速率窗口，**产品默认限流/生产 server 未改**；`Options.testHooks` 未导出、生产恒 nil |
| 桌面端（`t3`） | 元数据 `0.2.1`、本地 `replace` 编入 client 2.0.1；重建 `dist/GameLink.exe` 15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` / PE `0.2.1`（固定 `0.2.1.0`）；`desktop/scripts/check.ps1` exit 0（tsc、vitest 7 文件 67 用例、vite build JS 361.58 kB/gzip 112.13 kB、gofmt/vet/test）；无缓存 `go test ./... -count=1 -v` exit 0（`desktop` 约 2.3s：`FullFlow`、`CloseReleaseAndRestart`、新 `MemberInviteHistoryAtOnline` + 6 单测；`desktop/shell` 约 0.08s 13 用例）；`build.ps1` exit 0；新 LN-002 桌面测试真实 server 0.2.1 子进程 + client 2.0.1，`-count=1`/`-count=10` 全过 | 未启动 release exe；真实 WebView2/托盘视觉/关闭弹窗/OS 关机/SmartScreen 未自动验证；无 `-race`；仅修改桌面版本元数据/本地替换/新测试/desktop README，不改依赖版本/协议/桌面生产逻辑，未触碰 client/server/tests/根 docs/dist 旧归档/旧 SHA |
| 独立 QA 与版本/部署（`t4`，最终结论 PASS，Windows 本机可执行范围） | LN-001：`TestQA09_SecretStoreMagicSync` 静态防漂移 PASS，Windows 运行期产物断言 PASS，Linux 交叉 `build/vet/test -c` PASS（仅编译）；LN-002：真实 Manager 32 轮（m 12/p 12/n 4/g 4）+ 真实 CLI OS 子进程（version×2、admin `invite list`×5、player×6、host×1、`invite show`×2）全 PASS；LN-003：修复前 baseline QA04 `-count=200` → 35 FAIL（全部 `qa_persistence_test.go:484` EOF/强制关闭），`-count=30` 未触发；修复后 `-count=50`=50 PASS/0 FAIL（16.999s）、`-count=200`=200 PASS/0 FAIL（59.379s），两处 raw restart 各 `-count=10` 全 PASS（10+10，26.270s）；`tests/ -count=2 -shuffle=on -v` exit 0（36 顶层×2=72 PASS/0 FAIL，seed `1798139820621137600`，`ok … 131.734s`，墙钟 133.6s）；根 `scripts/check.ps1` exit 0（墙钟 74.6s）；`desktop/scripts/check.ps1` exit 0（墙钟 14.5s）；桌面 Go 无缓存 PASS；无 `.git` 源码副本（251 文件，含 15 个 tests 文件）`go test ./tests/ -count=1 -v` exit 0（35 PASS+1 SKIP 防递归，0 FAIL，`ok … 35.990s`）；Linux 交叉 build/vet/9 个 `test -c` 全 0；QA09 最终候选集 `candidates=251 textScanned=239 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32` PASS；QA10 `dockerfile`（含 `ARG VERSION=0.2.1`）/`compose`/`systemd_unit`/`server_example_config_v2`/`version_metadata_v021` PASS，`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE` | 真实 Linux 上的 `GLFILE2` 运行分支/全量 `tests`/`-race`、真实 Docker/systemd、真实桌面交互、真实硬件指纹变化、公网/WAN、GitHub Actions/代码签名/供应链均未实跑；详见 §5 与 QA 报告 §9.6 |
| 文档（`t5/docs-v021`） | 当前文档更新到 v0.2.1/2.0.1/`GLFILE2`；v0.2.0 发布/验收文档加历史注记并保留原文；新增本文、`release-v0.2.1.md`、`server-retest-v0.2.1.md`；文档自检（链接/围栏/表格/敏感）与 QA09/QA10 复跑结果见 §4 | 不修改代码/测试/部署/desktop README/`client-v2-api`/`protocol`/QA 报告/dist；不声称 Linux 实机通过 |
| **最终集成（`t6/release-v021`，最终文档/代码快照）** | 根 `scripts/check.ps1` exit 0（墙钟 **69.7s**；`tests` 63.710s）；`desktop/scripts/check.ps1` exit 0（tsc、vitest 7 文件 67 用例、vite 生产构建 JS 361.58 kB/gzip 112.13 kB、Go 全过）；桌面 Go 无缓存 `go test ./... -count=1 -v` exit 0（`desktop` ok 2.230s：`FullFlow` 1.60s、`CloseReleaseAndRestart` 0.26s、新 `MemberInviteHistoryAtOnline` 0.26s + 6 单测；`desktop/shell` ok 0.077s：13 用例）；`tests/ -count=2 -shuffle=on -v` exit 0（36 顶层×2=**72 PASS/0 FAIL**，seed `1798141731027079200`，`ok … 128.762s`，墙钟 130.0s）；LN-002 回归：`client` 5 用例 ×5=25 PASS、`cmd/gamelink-client` 端到端 ×5=5 PASS、QA 真实 Manager/真实 CLI ×5（10 PASS，`ok … 15.652s`，无 SKIP）、桌面真实 server 子进程回归 ×10=10 PASS（`ok … 3.719s`）；QA04 `-count=100`=**100 PASS/0 FAIL**（`ok … 27.439s`，墙钟 28.4s）、raw restart 各 ×5=10 PASS（`ok … 12.880s`）；最终快照 QA09/QA10 PASS（见 §4.3）；无 `.git` 受控源码副本全量通过（见 §4.3 / [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) §3.3）；Linux 交叉 `build ./...`、`vet ./...`、9 个包 `test -c` 全 0（仅编译/静态）；临时构建版本输出 `gamelink-server 0.2.1 (protocol v2)`（`-X main.version=9.9.9` 覆盖生效）、`gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；exe 两处同 SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`、15,794,176 字节、PE `0.2.1`/`0.2.1.0`、`NotSigned`；`dist/` 旧 v0.2.0 归档/旧 `SHA256SUMS`/旧交接与 `.tools/tmp` 旧验证二进制/目录已清理；全部受控改动提交 `main`，工作区干净 | 本机无 Docker/gcc/systemd/Linux 运行环境：真实 Linux 复测、`-race`、真实 Docker/systemd、真实 Windows 桌面人工（未启动 release exe）、公网/WAN、GitHub Actions、代码签名仍 **NOT RUN**；t6 未 tag、未推送、未生成归档/新版 `SHA256SUMS`（captain 冻结）；详见 §5 与 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) §4/§6 |

## 4. 发布审计核对记录

### 4.1 发布文件与历史归档

| 文件 | v0.2.1 处理 |
|---|---|
| [`docs/release.md`](release.md) | 本文件：`t5` 重写为 v0.2.1 发布清单；`t6` 写入最终集成证据、`dist/` 清理后的实际状态、最终快照复跑记录（§4.3）与“候选就绪、captain 冻结”检查表；v0.2.0 原文清单不再保留于本文件（v0.2.0 简版说明归档于 `release-v0.2.0.md`；v0.1.1 原文归档于 `release-v0.1.1-checklist.md`） |
| [`docs/release-v0.2.1.md`](release-v0.2.1.md) | 新增：v0.2.1 简版发布说明、LN-001/002/003、升级指南、产物候选值、证据与边界 |
| [`docs/release-v0.2.0.md`](release-v0.2.0.md) / [`docs/final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md) | 保留原文；顶部加历史存档注记并链接 v0.2.1 当前文档与本报告；旧版本/哈希/结论仅作历史（相对 `v0.2.0` 各仅新增顶部注记 2 行） |
| [`docs/final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) | `t6` 新增：v0.2.1 最终集成验收报告（PASS/Windows 可执行范围、差异与版本审查、质量门与 LN-001/002/003 复跑证据、无 `.git` 副本、Linux 交叉编译、exe 候选只读核对、`dist/` 清理记录、未实跑边界、captain 冻结交接清单与验收对照表） |
| [`docs/server-retest-v0.2.1.md`](server-retest-v0.2.1.md) | 新增：给 Linux 测试 Agent 的聚焦复测任务书（自包含安全规则/交付校验/报告格式） |
| [`docs/server-retest-v0.2.0.md`](server-retest-v0.2.0.md) | 保留原文并顶部加历史存档注记（链接当前 `server-retest-v0.2.1.md`）；其 0.2.0/2.0.0/旧哈希不适用于 v0.2.1 当前交付 |
| [`docs/final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`docs/final-acceptance.md`](final-acceptance.md)、[`docs/release-v0.1.1.md`](release-v0.1.1.md)、[`docs/release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`docs/release-v0.1.0.md`](release-v0.1.0.md)、[`docs/server-retest-v0.1.1.md`](server-retest-v0.1.1.md)、[`docs/server-test-agent-brief.md`](server-test-agent-brief.md)、[`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md) | 保留历史原文，未改 |
| [`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md) | QA 负责归档（63,126 字节，SHA-256 `6A950B16…A0B2A`，与修改前当前报告逐字节一致）；文档任务未改 |
| [`docs/protocol.md`](protocol.md)、[`docs/protocol-v2-notes.md`](protocol-v2-notes.md)、[`docs/client-v2-api.md`](client-v2-api.md)、[`desktop/README.md`](../desktop/README.md) | 协议正文未变；`client-v2-api.md`/`desktop/README.md` 由其 owner 更新，文档任务未改 |

### 4.2 文档自检与 QA09/QA10 复跑（`t5` 定稿时）

以下为 `t5/docs-v021` 在全部文档编辑完成后的实际复跑结果（日志保留在忽略目录 `.tools/tmp/`：`t5-qa09-qa10.log`、`docs-selfcheck-021.log`）：

- **QA09/QA10 聚焦实跑**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA10_DeployStaticReview' -count=1 -v` → **exit 0，`ok github.com/game-link/game-link/tests 0.623s`**，4 个顶层测试全部 PASS：
  - `TestQA09_RepositoryHygieneAndSecretScan` PASS（0.44s）：最终含新文档的候选集 `candidates=253 textScanned=241 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`（较 `t4` 的 251/239 增加 2 份新增发布/复测文档；合成向量命中数不变，仅精确放行；无新增违规）。
  - `TestQA09_RuntimeArtifactsContainNoKeys` PASS（0.10s）：Windows 运行分支真实 DPAPI（host/guest `backend=dpapi`、`secrets.dat`，其它文件无明文）；`TestQA09_SecretStoreMagicSync` PASS（0.00s）：静态核对非 Windows 回退 `GLFILE2`/`file-test-fallback`/`secrets.json` 0600 断言与 Windows `GLDPAPI2`/`dpapi`/`secrets.dat` 严格断言。
  - `TestQA10_DeployStaticReview` PASS（0.01s）：`dockerfile`（含 `ARG VERSION=0.2.1`）、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v021` 全 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（本机无 docker CLI，真实 Docker 未执行，不因此宣称 Linux/Docker 通过）。
  - 上述为 Windows 可执行范围；Linux 上 `GLFILE2`/`secrets.json` 运行分支、全量 `tests` 与 `-race` 仍 **NOT RUN**，由复测任务书覆盖。`tests/QA-REPORT.md` 未由文档任务修改。
- **文档自检脚本（仅扫描文档，不修改代码/测试/部署；剔除代码围栏与行内代码后解析 Markdown）**：扫描 14 个目标文档（README、SECURITY、本批更新/新增的当前文档及 3 份加注的 v0.2.0 历史文档），并对全部 24 个仓库 Markdown 文档做相对文件链接存在性核对。结果：
  - **链接**：全部文档共检出 **677 个相对链接目标，失效 0**（含 `docs/protocol.md` 目录锚点、历史归档相对链接与本批新增文档互链；`protocol.DataAs[T](resp)` 等行内代码示例已按代码剔除，不再误判为链接）。对目标文件带锚点链接核对 **29 个，失效 0**（README 新标题 `#从-v01x-升级到-v021不兼容全新初始化` 与 FAQ/发布文档引用一致）。未改 `protocol.md` 正文（非本任务范围）。
  - **代码围栏**：目标文档全部闭合，`bad_fences=0`。
  - **表格**：目标文档识别 **53 张表，列数/分隔行不一致 0**（含历史归档 `docs/final-acceptance-v0.2.0.md` 中行内代码正则里的 `|`；按行内代码剔除后计数，原文未改）。本批修改/新增文档的表格全部一致。
  - **敏感扫描**：目标文档无真实密钥、完整 `glhost_`/`GLI2-` 凭据、私钥 PEM、本机用户绝对路径或邮箱命中；唯一 IPv4 告警为 `docs/security.md` 原有 Docker 网桥默认网关的 RFC1918 私有保留示例地址（非真实主机信息，未改原文；本审计记录不复述该字面量）。当前更新文档中的 `GLFILE2` 为唯一现行回退魔数；旧魔数文字在**当前更新文档中 0 处**（历史归档/QA 基线原文保留）。`docs/development.md`、`docs/security.md`、`docs/faq.md` 已不再以旧魔数作为现行行为或对照字面量。
  - **范围说明**：`docs/protocol.md` 未改；`docs/client-v2-api.md`（client-dev）、`desktop/README.md`（gui-dev）、`tests/QA-REPORT.md`/`tests/`（QA）与 `dist/` 未由本任务修改。自检脚本/日志位于被忽略的 `.tools/tmp/`，不进入归档。

### 4.3 `t6` 最终快照复跑（最终文档与代码定稿后）

以下为 `t6/release-v021` 在写出本报告、更新发布/索引文档并清理 `dist/` 旧产物后的最终工作树上实际执行的结果（完整证据见 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) §3 与 §8；日志在忽略目录 `.tools/tmp/t6-*.log`）：

- **最终根质量门**：**exit 0**，墙钟 **69.7s**：`[ok] gofmt`/`go vet`/`go test`/`go build`；`tests` 63.710s（含最终文档候选集 QA09/QA10 扫描），日志 `.tools/tmp/t6-final-check-root.log`（含最终文档候选集下的 `tests` 全量，QA09 卫生/敏感扫描随最终文档通过）。
- **最终 QA09/QA10 聚焦**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v` → **exit 0**，`ok github.com/game-link/game-link/tests 38.868s`：8 个顶层测试全部 PASS、0 FAIL、0 SKIP（`TestQA09_RepositoryHygieneAndSecretScan`、`TestQA09_RuntimeArtifactsContainNoKeys`、`TestQA09_SecretStoreMagicSync`、`TestQA10_DeployStaticReview`，以及 `-run` 前缀同时匹配的 `TestQA09_OldVersionIncompatible`、`TestQA09_MalformedAndUnknownRequests`、`TestQA09_LimitsResourcesAndRateLimits`、`TestQA09_SourceCopyWithoutGit`）；QA09 卫生/敏感扫描最终受控候选集 `candidates=254 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`（合成向量精确放行，无违规）；QA10 子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v021`、`docker_runtime_availability` 全 PASS（后者记录 `DOCKER-UNAVAILABLE`，仅静态审查，未实跑 Docker）
- **最终文档自检**（在 `t5` 脚本基础上把本报告加入目标与全部文档清单）：扫描 **15 个目标文档 / 25 个全部 Markdown 文档**：相对链接 **723 个，失效 0**；带锚点链接核对 **29 个，失效 0**；代码围栏 **0 错误**；目标文档表格 **65 张，列数/分隔行错误 0**；敏感扫描命中 **1 处**——仅为 `docs/security.md` 原有的 Docker 网桥默认网关 RFC1918 私有保留示例地址（RFC1918 私有地址，非真实主机信息，未改原文，本报告复述时已脱敏）；当前 15 个目标文档中旧回退魔数字面量 **0 处**；历史归档/历史 QA 基线原文保留不计入当前口径。扫描脚本/日志仅位于被忽略的 `.tools/tmp/`（`docs-selfcheck-t6.py`、`t6-docs-selfcheck.log`），不进入归档
- **无 `.git` 受控源码副本（最终快照）**：**exit 0**：254 个受控文件复制到 `hasGit=False` 的 `.tools/tmp/t6-nogit/`（另复制被忽略的生成物 `desktop/frontend/dist/` 16 文件用于桌面 `//go:embed` 编译）；`gofmt`/`go vet`/`go build`、根模块 `go test ./... -count=1 -timeout 15m -v`（10 个包全部 ok，顶层 **216 PASS / 0 FAIL / 1 SKIP**——仅防递归的 `TestQA09_SourceCopyWithoutGit`，`tests` ok 46.417s）与桌面模块 `go vet`/`go test ./... -count=1 -v`（`desktop` ok 5.735s、`desktop/shell` ok 1.633s，**22 PASS / 0 FAIL**）全部通过
- **其余最终回归**：见 §3.3 末行与 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) §3.1：根/桌面质量门、桌面 Go 无缓存、`tests -count=2 -shuffle=on`（72 PASS/0 FAIL，seed `1798141731027079200`）、LN-002（客户端 25 + CLI 5、QA 10、桌面 10）、QA04 `-count=100`（100/100）、raw restart（10/10）、Linux 交叉 `build`/`vet`/9 个 `test -c` 全部 exit 0（仅编译，不宣称 Linux 运行）。
- **结论范围**：以上全部为 Windows 开发机可执行范围（Linux 交叉仅编译）；真实 Linux 实机/Docker/systemd/`-race`/真实 Windows 桌面人工等未实跑项见 §5，不得写成已通过。

## 5. 未实跑边界（如实披露，不宣称通过）

1. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支与全量测试**：`secrets.json` 0600 权限、`GLFILE2` 魔数断言/日志、Linux 上 `tests` 与 `go test -race -count=1 ./...`、Unix 属主保留测试、Linux 上的 QA04 压力多轮——**NOT RUN**（Windows 本机仅源码静态核对、Linux 交叉 `build/vet/test -c` 通过；`t4` 无 gcc、无 Linux/WSL 可执行环境）。由 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 阶段 A 覆盖。
2. **真实 Linux Docker 8443/udp**：`docker build`/镜像版本、compose 以非 root `65532` + host 网络 + 只读根 + 无 capability 运行、`init --listen 0.0.0.0:8443`、`healthy`、`ss -lunp`、`state_file` v2 落盘/重启恢复、v0.2.0→v0.2.1 保数据升级、v0.1.x 全新初始化抽检。本机无 Docker CLI，仅静态审查通过（QA10 记录 `DOCKER-UNAVAILABLE`）。由复测任务书阶段 B 覆盖。
3. **真实 Linux systemd 443/udp**：非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复、v0.2.0→v0.2.1 升级替换抽检、v0.1.x 全新初始化抽检。本机无 systemd；由复测任务书阶段 C 覆盖。
4. **真实 Windows 桌面交互（v0.2.1 exe）**：`t3`/`t4`/`t5`/`t6` 未启动 release exe；未做 WebView2 窗口渲染/交互、通知区图标显示与真实鼠标点击/右键动态菜单/置灰刷新、关闭询问弹窗（默认焦点/Esc/记住选择）、最小化到托盘、`WM_QUERYENDSESSION` 关机/注销、任务栏最小化差异、SmartScreen/签名/杀软。由复测任务书阶段 W 与 `desktop/README.md` 第 7 节人工复核；仅 App 绑定级真实 server/client Go 集成测试与前端测试通过，不能替代真实桌面会话。
5. **真实硬件设备指纹与 DPAPI 跨环境**：`MachineGuid`+SMBIOS UUID/卷序列号真实读取、换主板/重装后哈希变化；自动化测试用合成指纹；Windows 临时目录真实 DPAPI 已跑，但跨用户/跨机器与真实硬件变化未验证。
6. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU**：所有自动化端到端在回环（`127.0.0.1`、`127.77.x.y`）完成；外部可达性（复测阶段 D）为条件项，无可控第二台外网主机时如实 `NOT RUN`。
7. **`wails build` 可复现性、GitHub Actions 实际运行、代码签名、第三方依赖/供应链审计**：`t3` 已执行一次本地 `build.ps1` 得到候选；重建未必逐字节复现，以实际产物与 `SHA256SUMS` 为准；工作流仅本地 YAML/静态检查，首次运行以 GitHub Actions 为准；未签名 exe 可能触发 SmartScreen；不做供应链审计。
8. **发布冻结动作**：`t6` 已完成最终集成、受控改动提交 `main`、候选报告与被忽略旧产物/旧 `dist/` 归档清理；**annotated `v0.2.1` 标签、`dist/` 源码归档（tar.gz/zip）、新版 `SHA256SUMS`、可选 `RETEST-HANDOFF-v0.2.1.md`、Release 上传/推送仍是 captain/维护者的待办**，不是已执行事实；归档自身哈希不写入本文件，以随附 `SHA256SUMS` 为准。交接步骤见 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) 第 6 节。

## 6. 已知限制与缺陷状态

- **缺陷状态**：LN-001 已在测试/文档侧修复（Linux 运行仍待复测）；LN-002 已产品修复（client 2.0.1 + 桌面重建）并有 QA 独立回归；LN-003 已在测试夹具侧修复并回归。`t4` **未发现新的需要实现方返工的产品缺陷**；无已知阻断/高/中未决产品缺陷。既有安全/功能边界（服务端可见明文、指纹自算可伪造、单房主无 2FA/ACL、无 E2E、UDP 分片可丢等）不变，详见 [`security.md`](security.md) 与 [`faq.md`](faq.md)。
- **测试回退非生产**：非 Windows `secrets.json`（`GLFILE2`，0600）与合成指纹仅用于自动化测试；Linux 构建可做协议/CLI/服务端验证，但不是正式图形产品，不提供 DPAPI/真实硬件指纹语义。Windows 生产始终 `GLDPAPI2`/`secrets.dat`。
- **LN-002 语义边界**：修复保证的是「当前角色可见的邀请历史在就绪时完整、同步失败不静默」；不改变可见范围/历史 128 条淘汰/角色变更使邀请失效等协议语义；离线时仍不能生成/更换邀请码（`RefreshNetwork` 需要网络在线会话）。
- **桌面端**：未签名；真实窗口/托盘/关闭弹窗/关机需人工复核；日志仅内存 ≤500 条；浏览器 `npm run dev`/vitest 的 TS Mock 不是真实 exe 行为；生产 exe 已裁剪演示数据。
- **发布候选数值时效**：exe 候选值冻结于 `t3` 构建/`t4` 只读复核；若最终发布阶段重建或重新打包，维护者必须按新实测值更新 `README.md`、`release-v0.2.1.md`、`development.md`、`desktop/README.md` 与本节，并生成匹配的 `SHA256SUMS`。

## 7. 发布前检查表

| 项 | 状态 | 证据 / 说明 |
|---|---|---|
| 协议/数据格式/端口不变（补丁而非协议升级） | ✅ | 协议 `2`/`gamelink/2`/datagram 2 未改；`GLI2`/v2/`GLDPAPI2` 未改；Docker 8443、systemd 443 未改；QA10/版本断言 PASS（Windows）；`docs/protocol.md` 未改 |
| 服务端/客户端/桌面/部署/CI 版本一致（0.2.1 / 2.0.1 / v2） | ✅ | `t1`/`t2`/`t3`/`t4`：server 0.2.1、client/CLI 2.0.1、desktop 0.2.1/固定 0.2.1.0、Dockerfile/CI `VERSION=0.2.1`、wails/package/lock/info 0.2.1；`version_metadata_v021` 与实测产物 PASS |
| LN-001/002/003 修复并回归 | ✅（Windows 可执行范围） | QA `t4`：LN-001 测试/报告/文档同步+静态防漂移；LN-002 32 轮 + CLI 子进程 + 桌面 `MemberInviteHistoryAtOnline` PASS；LN-003 200/200、50/50、raw 10+10；修复前 baseline 35/200 FAIL 已记录；Linux 运行待复测 |
| 独立 QA 结论 | ✅ PASS（Windows 本机可执行范围） | [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9（`t4` 最终全量 exit 0，未发现新产品缺陷） |
| 根/桌面质量门、全量测试、无 `.git` 副本、Linux 交叉编译 | ✅（Windows/仅编译范围；`t6` 最终快照复跑） | 根 `scripts/check.ps1` exit 0（墙钟 **69.7s**；`tests` 63.710s）；`tests -count=2 -shuffle=on` **72 PASS/0 FAIL**（seed `1798141731027079200`，`ok … 128.762s`）；`desktop/scripts/check.ps1` exit 0；桌面 Go 无缓存 `desktop` 2.230s/`desktop/shell` 0.077s 全 PASS；无 `.git` 副本全量通过（254 文件、`hasGit=False`；gofmt/vet/build 与根模块 10 包全量测试 exit 0（216 PASS / 0 FAIL / 1 SKIP 防递归；`tests` ok 46.417s），桌面模块 vet/test 全过（22 PASS / 0 FAIL））；Linux 交叉 `build`/`vet`/9 个 `test -c` 通过（仅编译，不宣称 Linux 运行）；详见 §3.3、§4.3 与本报告 |
| 发布候选 `GameLink.exe` 重建与只读核对 | ✅ 候选完成；最终校验以随附 `SHA256SUMS` 为准 | `t3` 构建 `dist/GameLink.exe` 15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` / PE `0.2.1`/`0.2.1.0`；`t4` 与 `t6` 只读实测一致（未重建/未启动，两处同哈希同 mtime `2026-12-25 02:48:18`，`NotSigned`）；旧 0.2.0 `ab228e5b…` 仅历史 |
| 当前文档升级、v0.2.0 文档历史注记、新增发布/复测/验收文档与索引 | ✅（`t5` 更新；`t6` 收尾并新增本报告） | README/SECURITY/architecture/development/security/faq/deploy-docker/deploy-systemd 更新为 v0.2.1/2.0.1/`GLFILE2`；`release-v0.2.0`/`final-acceptance-v0.2.0`/`server-retest-v0.2.0` 加历史注记并保留原文；新增 `release-v0.2.1.md`/`server-retest-v0.2.1.md`/`final-acceptance-v0.2.1.md`、重写 `release.md`；README/development/docs 索引均链接本报告；t6 未改实现/测试/部署/QA 报告/`desktop/README.md` 正文 |
| 文档自检（链接/围栏/表格/敏感）与最终文档快照 QA09/QA10 复跑 | ✅（`t5` 见 §4.2；`t6` 最终快照见 §4.3） | `t6` 在最终文档定稿后复跑：QA09/QA10 PASS（`candidates=254 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`，合成向量精确放行 2/3、无新增违规；`docker_runtime_availability=DOCKER-UNAVAILABLE`（仅静态审查））；文档自检 15 个目标文档/25 个全部文档：相对链接 723/失效 0、锚点 29/失效 0、围栏 0 错误、表格 65 张/0 错误；敏感扫描仅 1 处原有 `docs/security.md` Docker 网桥私有示例（非真实信息）；目标文档旧回退魔数字面量 0 处；根质量门最终快照 exit 0 |
| 真实 Linux 复测（Docker 8443、systemd 443、`-race`、属主保留、`GLFILE2` 运行分支、LN-002 一次性 CLI、QA04 压力、全量/乱序两轮） | ⏳ **NOT RUN / 待外部** | 按 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 执行；报告结论交回前不得写成实机通过 |
| 真实 Windows 桌面人工复核（v0.2.1 exe，含 LN-002 首屏/重启邀请历史） | ⏳ **NOT RUN / 待人工** | 按复测任务书阶段 W 与 `desktop/README.md` 第 7 节；未启动 release exe、未绕过/触发 SmartScreen；无 Windows 桌面则如实 `NOT RUN` |
| 外部可达性/防火墙（条件项） | ⏳ 条件执行 / 可如实 `NOT RUN` | 无第二台外网主机或无可控云安全组时标 `NOT RUN（条件不具备）`，不得推断通过 |
| 最终发布冻结：annotated `v0.2.1` 标签、v0.2.1 源码归档（tar.gz/zip）、含 exe 与归档实际哈希的新 `dist/SHA256SUMS`、可选交付说明、GitHub Release 附件/推送 | ⏳ **待 captain（`t6` 已将受控改动提交 `main` 并清理旧产物）** | `t6` 已清理 `dist/` 旧 v0.2.0 归档/旧 `SHA256SUMS`/旧交接，当前 `dist/` 仅 v0.2.1 `GameLink.exe` 候选；captain 在最终提交上：创建 annotated `v0.2.1` 标签 → `git archive` 生成 `dist/game-link-v0.2.1-source.tar.gz`/`.zip`（仅受控文件，排除 `.git/`、`.tools/`、`node_modules/`、产物/缓存/真实数据/协作状态）→ 生成含 `GameLink.exe`（应为 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`）与两份归档实际哈希的 `dist/SHA256SUMS` → 可选生成 `RETEST-HANDOFF-v0.2.1.md`；归档哈希只写入随附 `SHA256SUMS`（不内嵌自引用）；历史 `v0.2.0` 标签保留；仓库未配置远端，推送/Release 由维护者执行；详见 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) 第 6 节 |
| `t6` 最终集成验收/候选报告、最终快照复跑 | ✅ 完成（`t6 [release-v021]`） | 受控改动 57 文件（50 修改 + 7 新增）提交 `main`，工作区干净；本报告（[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)）记录结论 PASS（Windows 可执行范围）、差异/版本/产物核对、质量门与回归证据、未实跑边界与交接清单；t6 未 tag/未推送/未生成最终归档；若 captain 后续重建 exe 得不同哈希，按 §2.2 注记同步全部文档并生成匹配的 `SHA256SUMS` |

---

*本清单随 v0.2.1 发布候选更新；`t6` 交付时发布候选已就绪并提交 `main`，最终冻结（标签/归档/`SHA256SUMS`/推送）由 captain 在最终提交上完成，交付以随附 `SHA256SUMS`、实际产物与冻结后的发布记录为准。*
