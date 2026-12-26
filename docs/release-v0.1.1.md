# Game Link（鸽链）v0.1.1 发布说明（历史存档）

> **历史文档（v0.1.1；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文是 v0.1.1 发布时的简版说明原文，仅作历史记录保留；其中 `gamelink/1`、`GLI1` 邀请码、v1 数据格式、旧产物哈希与“当前版本”措辞**不适用于 v0.2.4**。v0.2.0 起与 v0.1.x 协议/数据不兼容，v0.2.3 已冻结并完成外部 Linux 复测（[`release-v0.2.3.md`](release-v0.2.3.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)）；**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 文中指向 `release.md`、`deploy-docker.md`、`deploy-systemd.md`、`README.md` 的链接现指向 v0.2.4 文档；v0.1.1 的完整清单原文归档于 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)；v0.2.2/v0.2.1/v0.2.0 发布说明归档于 [`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)。
>
> 以下为原文：

> **版本**：`0.1.1`（协议版本 `1`，ALPN `gamelink/1`，协议未变）　**发布日期**：2026-12-23　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户与部署者的简版发布说明；完整发布清单、校验值、已执行验证证据与未实跑边界见 [`release.md`](release.md)。v0.1.0 的历史发布说明保留在 [`release-v0.1.0.md`](release-v0.1.0.md)。

## 1. 本版要点

v0.1.1 是依据 **v0.1.0 真实 Linux 实机测试报告**完成的修复版本，重点是让 Docker 默认部署在非 root 的最小权限下真正可启动。

| 编号 | 修复内容 | 对使用者的影响 |
|---|---|---|
| **D1** | Docker 默认部署由 `443/udp` + `cap_add: [NET_BIND_SERVICE]` 改为 **`8443/udp` 高位端口且不保留任何 capability**（`cap_drop: [ALL]`，无 `cap_add`）；`init` 必须带 `--listen 0.0.0.0:8443` 写入 `server.json`，`run` 与 `healthcheck` 读取同一配置（默认探测 `127.0.0.1:8443`）；服务端版本升至 `0.1.1` | Docker 用户：`init` 命令、防火墙/云安全组、客户端服务器地址与邀请码全部改用 **8443/udp**；从 v0.1.0 升级请按 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节迁移。**原生/systemd 部署不变**：`gamelink-server init` 默认仍是 `0.0.0.0:443`，systemd 单元仍以 ambient capability 绑定 443/udp |
| **D2** | QA 部署静态审查（`TestQA10_DeployManifestsStaticReview`）在无 `.git` 的源码归档中不再误报失败：改用隔离临时 git 仓库验证 `deploy/data/.gitignore` 的真实忽略语义 | 仅测试修复；源码归档内的 `go test ./tests/` 可正确运行。无产品改动 |
| **D3** | QA 运行产物审查（`TestQA09_RuntimeArtifactsContainNoKeys`）按平台区分密钥存储文件：Windows 仍严格断言 DPAPI `secrets.dat`；非 Windows 按测试专用回退 `secrets.json`（`file-test-fallback`、0600、`GLFILE1` 魔数）验证，不再误报为产品明文泄漏 | 仅测试修复；Windows 产品安全断言不放宽，非 Windows 测试回退仍**仅用于自动化测试**，不提供 DPAPI 保护。无产品改动 |
| **D4** | 两个有状态重启重连回归测试的旧状态同步竞态：先等待房主与成员真正离开旧在线会话（进入重连态）再重启，并新增 `Revision` 严格大于停机前等校验 | 仅测试修复；产品重连逻辑未改，测试不再偶发假失败。无产品改动 |
| 桌面端 | Windows 单 exe 版本资源升级并重建：`wails.json`、`build/windows/info.json`（固定版本 `0.1.1.0`，`FileVersion`/`ProductVersion=0.1.1`）、`backend.go`、前端包版本与 Mock/夹具版本字面量均为 `0.1.1` | 下载/使用 v0.1.1 的 `GameLink.exe`；数据目录与配置格式未变 |

## 2. 产物与校验值

| 产物 | v0.1.1 校验信息 |
|---|---|
| `GameLink.exe`（Windows x64 单文件，未签名） | 15,242,752 字节（约 14.54 MiB）；SHA-256 `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`（`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 一致）；`ProductVersion`/`FileVersion=0.1.1`、固定版本 `0.1.1.0`、`ProductName=Game Link（鸽链）` 不变 |
| 源码归档 `game-link-v0.1.1-source.tar.gz` / `game-link-v0.1.1-source.zip` | 顶层目录 `game-link-0.1.1/`；**SHA-256 见随归档交付的 `SHA256SUMS`**（归档不内嵌自身哈希；captain 已在最终发布提交上生成并冻结，实际值见随附校验文件） |
| 服务端二进制（从源码构建，不随仓库分发预编译二进制） | 默认 `version` 输出 `gamelink-server 0.1.1 (protocol v1)`；Dockerfile 默认 `ARG VERSION=0.1.1`；请以 `-trimpath -ldflags "-s -w -X main.version=0.1.1"` 构建 |
| 客户端 CLI / 核心 | 版本仍为 `gamelink-client 1.0.0 (协议版本 1)`，未改 |
| v0.1.0 历史产物 | `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`（同为 15,242,752 字节，仅作历史记录，不再作为 v0.1.1 校验值） |

> 若从源码重新构建 exe，Wails/Go 构建未必逐字节可复现；请以 Release 页面与随附 `SHA256SUMS` 为准。

## 3. 升级与使用提醒

- **Docker / Compose（v0.1.1 默认 8443/udp）**：
  - 全新部署：`cd deploy && docker compose build` → `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443` → `docker compose up -d`；UFW/云安全组放行 `8443/udp`；房主服务器地址与邀请码用 `宿主地址:8443`。
  - `init --force` 与 compose 流程中任何重新初始化都必须带 `--listen 0.0.0.0:8443`；漏写会让配置变成 `0.0.0.0:443`，非 root 容器启动时报 `permission denied`。
  - 从 v0.1.0 升级：保留 `deploy/data`（配置、证书、私钥、状态），仅把 `server.json` 的 `listen` 从 `0.0.0.0:443` 改为 `0.0.0.0:8443`（保持属主 `65532`），重新放行 8443/udp 并移除旧 443 规则；**不要**用 `init --force` 改端口（会更换建房密钥/证书与指纹）。邀请码内嵌 `host:443`，需更新房主服务器地址并重新生成/分发邀请码。详见 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节。
  - 对外 443 的可选做法：保持容器监听 8443、不加任何 capability，在宿主机网络层做保留真实源 IP 的 UDP 重定向；**不是默认配置，v0.1.1 未实现未验证**，须自行实机验证；或改用原生 systemd 默认 443。
- **原生 / systemd**：默认 `0.0.0.0:443/udp` 与 `deploy/gamelink-server.service` 未变，按 [`deploy-systemd.md`](deploy-systemd.md) 部署即可；本次只更新了构建示例中的版本号 `0.1.1`。
- **Windows 客户端**：替换为 v0.1.1 的 `GameLink.exe`（核对上面的 SHA-256）；数据目录（`%APPDATA%\GameLink`）与配置/密钥文件格式未变，替换前仍建议备份。
- **协议与客户端核心**：无变化，v0.1.0 的房主/成员/邀请码/服务端状态数据可继续使用（Docker 端口迁移涉及的地址与邀请码除外）。

## 4. 验证与未实跑边界

- **已在 Windows 开发机实际执行的证据**（详见 [`release.md`](release.md) §3.3 与 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)）：服务端/部署断言、D4 两个重连测试各 `-count=20` 全通过、D2 无 `.git` 归档副本的 QA10 全通过、D3 的 Windows DPAPI 断言通过、桌面质量门与单 exe 重建（版本资源、大小、SHA-256 核对）；独立 QA 最终回归（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12，结论 PASS）与最终集成验收已在 Windows 可执行范围完成。D3 非 Windows 分支与 `-race` 在 Windows 上无法运行（仅交叉编译/静态检查）。
- **尚未在真实 Linux 上执行、需外部测试机复测**：v0.1.1 的 Docker 默认 `8443/udp` 全流程（B1–B8）、Linux 下 `go test -race ./...`、D3 的 Linux 分支、D4 多轮稳定、systemd 抽检、外部主机 UDP 8443 可达性。测试方请按 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md) 执行；**在此之前不得把 8443 默认路径或 Linux 专属测试写成实机已通过**。
- **其他未实跑边界**：真实 WebView2 桌面窗口的自动化验证、GitHub Actions 实际运行、代码签名。完整列表见 [`release.md`](release.md) 第 5 节。
- 最终独立回归记录见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（PASS）；最终集成验收、提交面与发布交接见 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)；v0.1.1 归档哈希以随附的 `SHA256SUMS` 为准。

## 5. 已知限制

与 v0.1.0 相同（完整清单见 [`release.md`](release.md) 第 6 节、[README「已知限制」](../README.md#已知限制) 与 [`security.md`](security.md)）：中继服务端可见明文中继内容（非 VPN/端到端加密）；单房主主体、无 2FA/多房主/加入审批/按成员 ACL；邀请码持有即凭证、过期不撤销既有成员；踢人只吊销设备、不重置邀请码；UDP 不可靠、大包分片丢片即丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认不提供 443/udp（需高位 8443，见上）；非 Windows 的 `secrets.json` 仅为测试回退。

## 6. 相关文档

- [`release.md`](release.md)：v0.1.1 发布清单、校验值、执行证据、未实跑边界与检查表
- [`deploy-docker.md`](deploy-docker.md)：Docker/Compose 部署（默认 8443/udp、D1 历史、升级迁移）
- [`deploy-systemd.md`](deploy-systemd.md)：原生/systemd 部署（默认 443/udp）
- [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)：v0.1.1 Linux 聚焦复测任务书
- [`server-test-agent-brief.md`](server-test-agent-brief.md)：v0.1.0 Linux 实机测试任务书（历史）
- [`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance.md`](final-acceptance.md)：v0.1.0 历史发布与验收记录
