# Game Link（鸽链）v0.2.5 最终集成验收报告

> **历史归档注记（v0.2.6 时添加，2026-12-27）**：本文是 **v0.2.5 最终集成验收报告原文**（`t11/release-v025` 交付时快照，含其顶部既有“发布冻结与 GitHub 实跑注记（captain，2026-12-27）”），仅作历史记录，**原文不重写、不适用于 v0.2.6**。当前版本为 **v0.2.6**（稳定性与测试可靠性补丁：CI-01、LN-R025-01/02/03 修复、LN-R025-04 文档更正、LN-R025-05/06 交付与 Docker 复测建议；协议仍 `gamelink/2`；服务端 `0.2.6`、桌面 `0.2.6`、客户端核心/CLI `2.0.6`；官方扩展 `virtual-lan 1.0.0` 保持不变、不重发）。当前文档见 [`release-v0.2.6.md`](release-v0.2.6.md)、[`release.md`](release.md)（v0.2.6 候选清单）、[`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14；**v0.2.6 的最终验收报告 `final-acceptance-v0.2.6.md` 待 `release-v026` 产出**。本文的版本号、exe/扩展校验值（exe `e9573813…36da3`/16,531,968 B）、归档哈希、测试数字、PASS 结论与“仍为 NOT RUN 的边界”均只对应 v0.2.5。**v0.2.5 外部 Linux 复测后续事实**（本文写作时尚未取得）：A1/A2/A4/A5/C 为 0.2.5 系统级 PASS；A3.1 完整 `-race` 8 轮中 5 PASS/3 FAIL，暴露 LN-R025-01/02/03（均已在 v0.2.6 修复）；B Docker 因测试机出口受限 BLOCKED；D/W NOT RUN；LN-R024-01 与 LN-R023-01 因 A3.1 未全绿未正式关闭，待 v0.2.6 外部完整多轮 `-race` 全绿；v0.2.5 外部未整体全绿，不得据本文写成外部已通过。**v0.2.6 的 GitHub Actions 全部 job、v0.2.6 Release、外部 Linux 完整多轮 `-race`、Docker/systemd 0.2.6 实机与 Windows 真实行为尚未实跑，不预填通过。**

> **适用范围**：本报告针对 **v0.2.5 / `gamelink/2`**，是 `t11 [release-v025]` 的最终集成、差异/安全审查、最终快照复跑、`dist/` 清理与发布候选交付记录。基线为 v0.2.4 发布文档提交 `182f436`；相对该基线的全部 v0.2.5 改动由 `t11` 最终提交到 `main`。
>
> **脱敏声明**：本报告仅使用仓库相对路径、占位符、回环/RFC1918/RFC5737/组播示例地址与合成测试数据，不包含真实服务器、域名、密钥、邀请码、证书、个人数据或本机绝对路径。文中的 `0.2.5.0`、`0.2.4.0` 等点分数字是 Windows 版本资源或历史版本占位，不是 IPv4 主机地址。命令日志位于被忽略目录 `.tools/tmp/t11/`，不进入版本库、源码归档或发布包。
>
> **最终结论**：**PASS（仅限本 Windows 开发机可执行范围 + 本机 Windows 上的 Linux 交叉编译 + 继承的 WSL2 Linux 真实 `-race`/独立 QA 范围 + 离线/本地发布物一致性）**。**未发现阻断 v0.2.5 发布的产品缺陷**；v0.2.5 发布候选就绪，可由 captain 在最终提交上冻结。**真实 GitHub Actions/Release 在线签名发布与在线下载、真实 Wintun 驱动/适配器、`GameLinkVlanHelper` 真实 SCM 服务、UAC、防火墙/网络位置生效、双机广播/mDNS/SSDP、休眠恢复、真实 exe/WebView2、外部独立 Linux/云主机/公网、Docker/systemd 实机、Windows 原生 `-race` 均未实跑（NOT RUN）**，详见 §5；本报告不把这些项写成已通过。
>
> **归档与自身哈希**：源码归档（`dist/game-link-v0.2.5-source.tar.gz`/`.zip`，顶层目录 `game-link-0.2.5/`）、`dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.5.md` 由 `t11` 在最终提交上生成**候选**，由 captain 在发布阶段核对/冻结；归档自身哈希只写入 `dist/SHA256SUMS` 与交接说明，不内嵌到会被打进同一归档的本文档或其他当前文档。本报告不内嵌最终提交哈希（精确值见 `dist/RETEST-HANDOFF-v0.2.5.md` 与交付报告）。
>
> **发布冻结与 GitHub 实跑注记（captain，2026-12-27）**：captain 已通过 GitHub API 写入仓库 Actions Secret `EXT_VLAN_SIGNING_KEY`（私钥仅从本机忽略文件读取，未打印/未入库），并真实触发 `.github/workflows/extension-release.yml`：`dry_run=true` 运行 `51997185065` 与正式运行 `51997467696` 均 **success**。正式运行在 `windows-latest` 重建扩展 zip（1,998,714 B / `cdb3cd3d…ff2b3`，与本地确定性构建一致）、以 Secret 签名清单并用内嵌生产公钥验签，创建独立 GitHub Release `ext-vlan-v1.0.0`（Release ID `498781316`，target `d4a25a0`），上传 `gamelink-ext-virtual-lan-1.0.0.zip` 与 `extensions-manifest.json`（819 B，SHA-256 `54cdf96a…bfb8a3`）；随后 `github-actions[bot]` 将重签后的 `extensions/manifest.json`（签名 `fb70f2c5…cca03`）提交到 `main`（提交 `9e9f5ab`）。captain 已在线拉取 `raw.githubusercontent.com` 的 `main` 签名清单（SHA-256 `54cdf96a…bfb8a3`）并下载 Release 资产，运行内嵌生产公钥 `gamelink-extsign verify -in <raw manifest> -asset <downloaded zip>` 返回 `manifest_ok=true`、`asset_verified=true`、`package_layout_checked=true`。captain 已在最终发布提交上创建 annotated `v0.2.5` 标签，重新生成并冻结 v0.2.5 源码归档、新版 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.5.md`，并创建主程序 GitHub Release `v0.2.5` 上传发布资产。
>
> **本报告正文中关于“t11 交付时 / GitHub Actions、Release、在线 raw 获取尚未执行 / 待 captain 冻结或上传”的表述为 t11 交付时的历史快照**，不适用于冻结发布后的状态；当前交付状态以 git 标签 `v0.2.5`、GitHub 仓库/Releases 与 `dist/` 随附校验文件为准。**仍为 NOT RUN 的边界**：真实 Wintun 驱动加载/适配器、真实 SCM `GameLinkVlanHelper` 服务/UAC/防火墙/网络位置生效、真实双机单播/广播/mDNS/SSDP/游戏发现、休眠恢复、真实 `GameLink.exe`/WebView2 人工交互、外部独立 Linux/云主机/公网/NAT、Windows 原生 `-race`、Docker/systemd 0.2.5 实机与 v0.2.4→v0.2.5 升级、外部独立主机 LN-R024-01 复测。本注记不把这些未实跑项写成已通过。

## 1. 任务范围、方法与边界

- **任务**：`t11 [release-v025]` —— v0.2.5 最终集成、差异与安全审查、最终快照质量门/压力复核、`dist/` 清理与候选生成、最终验收文档、发布文档回填、最终提交；不创建标签、不推送、不写 Secret、不触发 workflow、不创建 Release。
- **输入**：`t1` 协议/清单契约、`t2` 扩展签名/发布流水线、`t3` 服务端 VLAN、`t4` 客户端 VLAN 核心、`t5` `extensions/virtual-lan`、`t6` 静态文案精简、`t7` 桌面扩展管理与 0.2.5 单 exe、`t8` LN-R024-01 测试同步、`t9` 独立 QA、`t10` 文档/用户手册/复测任务书，以及仓库实际文件/日志。
- **方法**：`git diff`/状态清单按域审查；关键安全/兼容路径源码核对（服务端 VLAN 控制/数据面/持久化、客户端数据面校验、桌面扩展管理与 IPC 编排、helper 安装/防火墙/IPC、签名/验签/workflow、静态文案 diff token 扫描）；核对 exe 双份字节/PE/大小/SHA 与 `desktop/README.md`；核对签名清单与候选/重建扩展 zip；Windows 开发机（Windows 11，Go 1.27.5 windows/amd64，`CGO_ENABLED=0`，无 docker/systemd）实跑最终快照质量门、压力、VLAN/扩展多轮与 Linux 交叉编译；在最终文档定稿后复跑 QA09/QA10 与 Markdown 自检；最后清理 `dist/` 旧文件/忽略临时残留、提交并生成最终提交上的源码归档/校验清单/交接说明候选。
- **环境边界**：本机无法执行真实 Wintun 内核驱动、真实 SCM 服务/UAC 弹窗/防火墙生效/双机发现/休眠；没有 docker CLI/systemd；Windows 工具链无 C 编译器（Windows 原生 `-race` 未跑）。WSL2 Linux 真实 `-race` 与外部范围证据来自独立 QA `t9`（见 §4.7 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13）；`t11` 在本机复跑了 Windows 可执行范围与 Linux 交叉编译，并**继承引用** QA 的 WSL2/race 证据，不把 WSL2 等同于外部独立 Linux 主机。

## 2. 差异审查（v0.2.4 → 最终候选）

### 2.1 变更总览

相对基线 `182f436`（v0.2.4 发布文档）：**修改 110 个已跟踪文件、新增 102 个受控文件（含本报告）、最终受控文件 372 个**（含集成期修复的 `.gitattributes`；`dist/`、`.tools/`、构建产物、密钥、日志均不纳入受控文件/归档）。

| 区域 | 变更文件（约） | 主要内容与审查结论 |
|---|---:|---|
| `pkg/protocol`、`pkg/config`、`pkg/extmanifest` | 23 | gamelink/2 可选能力/消息/数据报/IPC/校验、`state_file` v2 可选 `vlan`、官方清单规范化/Ed25519 验签/包校验；既有冻结类型/默认 Limits/权限/语义未改；新增共享测试覆盖编解码/边界/篡改/持久化不变量 |
| `server/` | 15 | VLAN 控制面/数据面/持久化接入 `state`/`conn`/`server`；房间 CRUD/权限/全局单房间/租约分配与冲突/清理、服务端重组与源校验、限速、单播/广播/组播房间内扇出/无出口；旧 TCP/UDP 中继代码路径未改语义，单元/集成测试与旧回归通过 |
| `client/`、`cmd/gamelink-client` | 20 + 2 | VLAN 能力查询/状态/事件、房间与租约 API、覆盖层发送/回调度/重连清理/旧服务端非终态回退；`ClientVersion=2.0.5`；核心中继语义未改，旧服务端仿制与真实服务端集成测试通过 |
| `cmd/gamelink-server`、`deploy/Dockerfile`、`.github/workflows/ci.yml` | 4 + 1 + 1 | 服务端版本 `0.2.5` 与注释；Dockerfile `ARG VERSION=0.2.5`、CI `--build-arg VERSION=0.2.5`；协议仍 `gamelink/2`、部署端口/加固语义不变 |
| `desktop/`（Go + 前端 + 构建元数据/README） | 48 | 扩展管理（固定官方清单 URL/内嵌公钥验签/SHA-256/zip 校验/原子安装/更新回滚/卸载失败保留/状态持久化）、helper 命名管道 IPC 客户端与编排、VLAN 房间/租约 UI 与扩展页、Mock/测试同步、`appVersion=0.2.5`/`0.2.5.0`、重建单 exe；既有功能回归通过 |
| `extensions/`（清单/README/schema + `virtual-lan`） | 40 | 官方已签名清单、schema/README、`virtual-lan 1.0.0` 独立 helper/服务实现（Wintun 封装、受保护命名管道、UAC 安装器、防火墙/网络位置命令、休眠/清理、确定性打包、人工清单与只读收集脚本）；未编入主 exe |
| `tests/`、`cmd/gamelink-extsign`、`scripts/`、`.github/workflows/extension-release.yml` | 15 + 2 + 1 + 1 | LN-R024-01 跨客户端快照同步修复与同类审计（仅 `tests/`）；QA09/QA10 版本/白名单/特殊地址精确更新；新增 QA11/12/13 独立扩展安全/VLAN/helper 测试与 QA 报告 §13；归档 `tests/QA-REPORT-v0.2.4.md`；离线签名/验签 CLI、本地演练脚本、手动发布 workflow |
| `docs/`、`README.md`、`SECURITY.md` | 38（含本报告） | 当前文档升至 v0.2.5/2.0.5/0.2.5；新增用户手册、发布说明/清单、Linux 复测任务书、扩展/VLAN 技术契约；历史文档归档注记；`t11` 回填发布状态/§4.3/§7/链接并新增本报告；未改归档正文/QA 报告历史结论 |

**集成期发现并修复的打包可复现性问题（`t11`，仅 `.gitattributes`）**：`.gitattributes` 原有 `* text=auto eol=lf` 会在提交/CI 检出时把 `extensions/virtual-lan/third_party/THIRD_PARTY_NOTICES.txt` 与 `wintun-0.14.1-LICENSE.txt` 的本地 CRLF 归一为 LF（工作树 8,306/5,431 字节 → 暂存/检出 8,222/5,347 字节），使确定性打包输入与本地候选 zip 不同，进而令 GitHub runner 重建的 zip 大小/SHA-256 偏离 `cdb3…ff2b3`。`t11` 在 `.gitattributes` 对这两份**打包输入许可证文本**设置 `binary`（保留原始字节、不做换行转换/文本 diff），重新暂存后 staged blob 与工作树逐字节一致（CRLF 各 84 处），`git diff --cached --check` 仍为 exit 0；其余 zip 输入（`extension.json`、`LICENSE`、`README.txt`、Go 源码）本地/暂存均为 LF。这样 GitHub Actions 检出得到的打包输入与本地一致，配合固定 Go 1.27.5 与确定性打包预期重建 zip 仍为 1,998,714 B/`cdb3…ff2b3`；**真实 runner 尚未运行**，发布时仍以 `extension-release.yml` 实跑与清单验签为准（若 CI 字节仍不同，工作流会用实际字节重签并提交新清单）。

### 2.2 协议兼容与安全边界审查

- **协议未升版本**：`ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`ConfigVersion=2`、`StateVersion=2`、邀请码 `GLI2`、`GLFILE2`/`GLDPAPI2`、角色枚举 1..4、既有消息/字段/错误码/默认 Limits/RateLimits、TCP/UDP 中继语义均未改变；VLAN 是可选能力 `"vlan"`，旧服务端省略 `capabilities/vlan` 时客户端回退识别并映射 `UNSUPPORTED_MESSAGE`/`VLAN_UNSUPPORTED` 为非终态“不支持”，不发送 VLAN 请求、不崩溃；旧客户端不发能力、不收到 `EVENT_VLAN_STATE`，kind=2 数据报被旧解码器丢弃，行为不变。
- **持久化兼容**：`state_file` 仍 `version: 2`；新增可选 `vlan` 对象，无房间/租约时省略，旧 v0.2.4 状态（无 `vlan`/`null`）可直接加载；房间/租约严格校验（网络归属、子网不重叠、IP 符合模式/规划、访客不得持有租约、跨网络全局单房间）；v0.1.x 状态仍拒绝；**降级警告**（旧 v0.2.4 服务端读取含 `vlan` 的新状态会在其下次保存时丢弃 VLAN 数据，回退前须备份）已在发布说明/技术契约披露。v0.2.4→v0.2.5 保数据升级路径未被本机 Docker/systemd 实机实测（NOT RUN，交外部复测）。
- **鉴权与权限**：服务端按会话实时角色校验房间管理（仅房主/管理员）、加入/租约变更（非访客）、离开幂等；成员租约持有者当前角色须为管理员/玩家；数据面以会话身份绑定房间租约、外层/内层源 IP 必须等于租约 IP；跨房间/跨网络/伪造源/未加入/访客/非成员/超限/坏校验和均静默丢弃；无出口网关/默认路由/IPv6/DHCP/ARP/L2/NAT/ICMP 代答/服务端主机栈注入；TTL/首部/负载原样透传。源码审查与 QA12 真实 server+client 集成（独立测试）相符。
- **LN-R024-01**：修复仅在 `tests/`（等待 actor 自己的公开快照后断言；新增等待 helper 与同类缺口修复），产品运行时未改；`t11` 实跑 QA06 `-count=200` 与 QA04 `-count=300` 通过；外部独立主机复测仍是最终关闭依据（`server-retest-v0.2.5.md` A5/A3），不在本报告写成已完成。
- **既有低风险边界**：`LN-R023-02`（Linux 临时端口范围与回环监听冲突，运行时未改）仍为已知限制，已在 FAQ/发布文档保留避开临时端口建议；未发现新增产品缺陷。

### 2.3 实现域审查要点

- **服务端 VLAN**：房间/租约状态由 `Server.mu` 保护；成功变更先原子持久化再响应/广播，落盘失败回滚（房间更新在候选副本上筛选租约、删除房间失败恢复、成员角色/踢出/删网清理沿用原子回滚路径）；自动分配最小空闲池地址、静态范围/占用/保留地址校验、幂等重复加入语义与契约一致；数据面每连接重组器（64 未完成、5 秒超时、最旧淘汰）+ 每连接/每房间令牌桶（默认 1000 包/s、4 MiB/s；5000 包/s、32 MiB/s）+ 每目标有界出站队列（满则丢该目标、不阻塞控制流/其他目标）+ 独立发送协程；`VLANStateEvent` 仅发给通告 `"vlan"` 的已绑定在线会话。`server -run VLAN -count=5` 与 QA12 通过。
- **客户端核心**：能力查询/旧服务端回退、全量快照/事件应用、租约/房间生命周期与重连/断线清理、`SendVLANPacket` 校验（合法 IPv4/源=租约 IP/长度与分片上限）与接收重组/源目的过滤/有界队列/回调隔离；旧服务端测试、真实服务端集成与 provider `client -run VLAN -count=5` 通过。
- **扩展与打包**：`extensions/virtual-lan` 独立源码（`cmd/gamelink-vlan-helper`、`helper/*`、`cmd/vlan-pack`、`scripts/build-package.ps1`、`manual-verify.ps1`、`extension.json`、第三方声明/许可、人工清单）；Wintun 0.14.1 amd64 固定发行包/`wintun.dll`/许可证 SHA-256 强制校验并在本机 `Get-AuthenticodeSignature` 为 `Valid (WireGuard LLC)`；确定性打包（固定条目顺序/1980 时间戳/Deflate/0644/无 extra/comment；Go `-trimpath -buildvcs=false -ldflags "-s -w -buildid="`）；`build-package.ps1` 在 `t11` 再次重建 zip 字节与已签名清单一致。**真实 Wintun/SCM/UAC/防火墙/双机/休眠未执行（NOT RUN）**，仅 provider/真实测试进程内命名管道/命令生成与人工清单覆盖。
- **桌面**：扩展管理器仅固定官方 HTTPS 清单（90s 超时、重定向限制）、内嵌生产公钥验签、官方 Releases 下载、`VerifyVLANPackage` + 安全解压白名单、`staging` 原子切换、已启用拒绝更新、更新失败回滚/恢复旧服务、卸载部分失败保留并报告；IPC 客户端/编排仅用户启用且持活动租约时下发 `enable`/`update_lease`，无租约/断开/离开/降级/删房/退出时 `disable`/清理，重连/休眠后按权威状态恢复，不额外 UAC；扩展页/VLAN UI 与旧服务端“需要升级服务端”状态由前端 8 文件 72 用例及 Go 测试覆盖。**未启动真实 exe/WebView2/人工 UI（NOT RUN）**。

### 2.4 静态文案精简审查

- `t11` 对 `git diff -U0 -- desktop/frontend/src` 独立扫描错误/日志/诊断关键 token（`toast('error'`/`toast("error"`/`setError(`/`errorMessage`/`listenErrors`/`statusMessage`/`diagnostics`/`log.message`）：删除行命中 **0**、新增行命中 **0**；与 QA 报告 §13.4 的逐文件/token 审计一致。
- 既有 16 个 UI 源文件仅静态说明与非错误 toast 精简；`App.tsx` 仅扩展入口接线；日志行/日志原文/错误码/错误 toast/诊断/安全与不可逆确认保留；7 处测试期望仅同步非错误 toast。后端错误文本、客户端 `ErrorText`、运行日志未被文案任务改动（v0.2.5 仅新增 VLAN/扩展错误码与文案）。

### 2.5 签名、发布流水线与密钥安全审查

- `extensions/manifest.json`：严格四字段信封（`schema=1`、`algorithm="ed25519"`、`payload` 规范 JSON 字符串、128 位小写 hex `signature`），无未签名可篡改行为字段；签名输入 `ASCII("gamelink/ext-manifest/v1\n") || payload`。`verify` 内嵌生产公钥结果：`manifest_ok=true`、`virtual-lan 1.0.0`、`size=1998714`、`sha256=cdb3cd3d…ff2b3`、`asset_verified=true`、`package_layout_checked=true`；签名前缀 `fb70f2c5…cca03`（完整值见清单）、内嵌公钥 `5badfdb4…31ddaa`。
- 生产私钥只存在于被 `.gitignore` 忽略的本机文件 `.tools/keys/ext-vlan-signing-key.b64`（从未打印/入库/上传/写入日志或报告）；仓库仅含公钥常量与合成测试密钥。`t2` 与 `t11` 的本地签名/验签演练使用该本机私钥文件经 `-key-file`/环境变量读取，工具只输出公钥/摘要与 `key_source` 路径，不输出密钥材料；QA 未读取私钥内容。
- `.github/workflows/extension-release.yml` 经 `t2` 解析校验（PyYAML + 11 个 PowerShell run 块 Parser）与 QA11 静态审计：仅 `workflow_dispatch`；顶层 `contents: read`，仅 release job `contents: write`；Secret `EXT_VLAN_SIGNING_KEY` 只作签名步骤 env、非空校验、不进命令行参数/artifact/日志；构建 job 仅读并上传 zip artifact；release job 用 `cmd/gamelink-extsign sign` 重签后以生产公钥 `verify`、复跑测试、再创建/更新独立 Release 并上传 zip 与签名清单副本、最后 fetch/rebase/push 已签名清单到 `main`（`[skip ci]`）；`dry_run=true` 不发布不推送。
- **真实 GitHub Actions/Secret/Release/在线 raw 下载均 NOT RUN**；仓库未配置远端，未 push/tag/写 Secret。GitHub 侧 Secret 权限/分支保护/runner 日志脱敏与外部泄露扫描需发布阶段核验。

### 2.6 文档与 QA 一致性

- `tests/QA-REPORT-v0.2.4.md` 与修改前 `HEAD:tests/QA-REPORT.md` 的 git blob 哈希相同（`7c1e067118fd88ebc2e66dcaa55ff5ab1600c5c6`），大小 **222,607** 字节、SHA-256 `A356927408B27F28825E90B7B880773B708A6E13C7C1AE686B5B003C879821B1`，未被改动；当前 `tests/QA-REPORT.md` 原 §0–§12 保留并追加 §13（QA t9）。
- `t10` 文档自检/状态与 `t11` 回填一致：当前发布文档不再宣称 `dist/SHA256SUMS` 为 v0.2.4 旧值或 `final-acceptance-v0.2.5.md` 待产出；`release.md`/`release-v0.2.5.md` 明确区分本地已实跑证据与 NOT RUN 外部项；QA 报告中关于 `scripts/extension-release-local.ps1` 未用真实生产私钥执行的表述属于 QA 复验当时快照，`t2`/`t11` 已用本机忽略私钥完成本地演练并记录于本报告，**真实 GitHub Actions/Release 仍 NOT RUN**。
- 本报告、`release.md`、`release-v0.2.5.md` 与其它被打进源码归档的当前文档均**不内嵌源码归档自身哈希**；归档大小/哈希/受控文件数只写入 `dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.5.md`。

## 3. 产物核对、`dist/` 清理与归档候选

### 3.1 `GameLink.exe` 候选（只读核对，未启动）

| 项 | 实测 |
|---|---|
| 路径/一致性 | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节相同（mtime 均 2026-12-27 01:43:30 +08:00） |
| 大小 / SHA-256 | **16,531,968 字节（约 15.77 MB）** / `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3` |
| PE 版本资源 | `FileVersionInfo`：`FileVersion=0.2.5`、`ProductVersion=0.2.5`（固定数值 `0.2.5.0`）；`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe`、`CompanyName=Game Link` |
| 文档一致 | 与 `desktop/README.md` §1 大小/SHA/PE/内嵌标记说明一致；exe 未签名、未启动、未绕过 SmartScreen；内嵌标记扫描由 QA t9/桌面 provider 完成 |

### 3.2 官方扩展候选与签名清单

| 项 | 实测 |
|---|---|
| 候选 zip | `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（被忽略，不提交；本地扩展 Release `ext-vlan-v1.0.0` 候选资产）：**1,998,714 字节** / `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3` |
| zip 根目录普通文件 | `extension.json`(372 B)、`gamelink-vlan-helper.exe`(4,019,712 B)、`wintun.dll`(427,552 B，官方 0.14.1 amd64 未修改，Authenticode Valid/WireGuard LLC)、`LICENSE`(1,079 B)、`THIRD_PARTY_NOTICES.txt`(8,306 B，含 Wintun 许可证全文)、`README.txt`(2,205 B)；无目录条目/子目录/链接/加密/重复/额外条目 |
| 签名清单 | `extensions/manifest.json`（受跟踪）：`id=virtual-lan`、`version=1.0.0`、`release_tag=ext-vlan-v1.0.0`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`download_url=https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip`、`min_client_version=min_server_version=0.2.5`、`platforms=["windows"]`、`size=1998714`、`sha256=cdb3cd3d…ff2b3`；`generated_at=1798303989`；签名 `fb70f2c5…cca03` |
| 生产信任根 | `pkg/extmanifest/official_key.go` `OfficialPublicKeyHex=5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa`；对应私钥只在本机忽略文件（不打印内容） |
| 重建与验签 | `t11` 运行 `scripts/extension-release-local.ps1`：先跑 `pkg/extmanifest`/`cmd/gamelink-extsign` 测试，再调 `extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0` 重建 zip（扩展 vet/测试通过、helper 构建、`wintun.dll` Authenticode Valid、确定性打包），重建 `size=1998714`/`sha256=cdb3cd3d…ff2b3` 与前值一致；用本机生产私钥签清单副本并以内嵌生产公钥 `verify -asset` 得 `manifest_ok/asset_verified/package_layout_checked=true`；官方 `extensions/manifest.json` 未被演练修改，演练副本已清理；随后再次 `verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip` 通过。**在线 Release 上传/在线下载 NOT RUN。** |

### 3.3 `dist/` 旧文件清理记录（`t11` 执行）

| 清理对象（清理前） | 大小 / SHA-256（清理前实测/记录） | 处理 |
|---|---|---|
| `dist/game-link-v0.2.4-source.tar.gz` | 5,037,625 字节 / `7f0d5c5a27ec27f1a36e96588f3818443b8810ef04cf6497ae1e54cd0d1e2865` | **已删除**（旧 v0.2.4 源码归档，不可用于 v0.2.5） |
| `dist/game-link-v0.2.4-source.zip` | 5,264,305 字节 / `0e17455aa48c9d60cc56f8d8948e1bad17949addefbe9b41c88ce58deb77265b` | **已删除** |
| `dist/RETEST-HANDOFF-v0.2.4.md` | 12,154 字节（旧交接说明） | **已删除**（旧版仅历史） |
| `dist/SHA256SUMS`（清理前） | 270 字节，内容为 v0.2.4 三行旧值（含旧 exe `f182…`、旧归档） | **已删除**；随后由 `t11` 在最终提交上重生成 v0.2.5 候选校验清单 |
| `dist/compat/`（`COMPAT-SHA256SUMS` 97 字节、`game-link-v0.2.0-source.tar.gz` 4,379,343 字节 / `156462dca039a1a3f6a4c35dd800f46b49949a60341a5e581fa70cbd63006b2c`） | 旧兼容测试输入 | **已删除**（新兼容输入如需由 captain 用不可变 `v0.2.0` 标签重新生成；v0.2.5 主发布不附带） |
| `dist/extension-release-local/` | 旧空/临时本地演练目录 | **已删除** |
| 仓库根 `gamelink-client.exe` | 12,473,856 字节（被忽略的临时测试二进制，非受控产物） | **已删除**；仓库根不再有临时 exe/dll/zip/test |
| `.tools/tmp/` 忽略临时残留 | QA/验证遗留的临时二进制/副本/构建目录（含 `desktop-build-check.exe`、`go-build*`、旧测试临时目录、无 `.git` 副本、交叉 `.test` 二进制、旧演练目录等） | **已清理**（保留 `.tools/go`、`.tools/bin/wails.exe`、`.tools/downloads`、`.tools/keys/` 私钥与本机证据日志目录 `.tools/tmp/t11/`、QA/发布日志；均被忽略，不入库/归档） |

- **清理后保留的候选**：`dist/GameLink.exe`（§3.1）、`dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（§3.2）；以及由 `t11` 在最终提交上生成的 `dist/game-link-v0.2.5-source.tar.gz`、`dist/game-link-v0.2.5-source.zip`、`dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.5.md`。
- **源码归档候选**：从最终提交用 `git archive` 生成，顶层目录 `game-link-0.2.5/`；只含受控文件，不含 `.git/`、`.tools/`、`.agent-teams/`、`dist/`、`node_modules/`、构建产物、真实证书/密钥/日志/状态/数据；包含 `extensions/manifest.json`、`extensions/virtual-lan/`、`.github/workflows/extension-release.yml`、`pkg/extmanifest/`、`tests/QA-REPORT.md`、`tests/QA-REPORT-v0.2.4.md`、本报告与全部当前发布/技术文档。受控文件数、归档大小/SHA-256 见 `dist/RETEST-HANDOFF-v0.2.5.md` 与 `dist/SHA256SUMS`（本文档不内嵌）。
- **新版 `dist/SHA256SUMS`**：三行，分别对应主发布资产 `GameLink.exe` 与两个源码归档（`game-link-v0.2.5-source.tar.gz`、`game-link-v0.2.5-source.zip`），不内嵌自身哈希。**扩展候选 zip 不列入主 `SHA256SUMS`**：它属于独立 Release `ext-vlan-v1.0.0`，其字节数/SHA-256 已由受签名清单 `extensions/manifest.json` 固定（并在本报告 §3.2 记录）；主 Release 资产校验清单只覆盖随附的三个主资产，保证 `sha256sum -c` 对主 Release 下载目录成立。
- **`dist/RETEST-HANDOFF-v0.2.5.md`**：本地生成的复测交付/交接说明（最终提交哈希、`dist/` 实际清单、候选值、SHA256SUMS 内容、captain 发布与外部复测指引）；不提交入库；captain 可在冻结时核验/替换。

### 3.4 版本一致性核对

| 组件/文件 | 实测值 |
|---|---|
| 服务端 | `cmd/gamelink-server` `defaultVersion="0.2.5"`；QA provider `gamelink-server 0.2.5 (protocol v2)`；`deploy/Dockerfile ARG VERSION=0.2.5`、`.github/workflows/ci.yml --build-arg VERSION=0.2.5` |
| 客户端核心/CLI | `client.ClientVersion="2.0.5"`、CLI help/JSON `2.0.5`、协议 `gamelink/2`；`protocol=2`、ALPN `gamelink/2` 不变 |
| 桌面 | `desktop/backend.go appVersion="0.2.5"`、`desktop/wails.json productVersion="0.2.5"`、`desktop/build/windows/info.json` 固定 `0.2.5.0`（`0804`/`0409` 的 `FileVersion/ProductVersion=0.2.5`）、`package.json`/`package-lock.json` 根包 `0.2.5`、exe PE 实测 `0.2.5`/`0.2.5.0` |
| 官方扩展 | `extensions/virtual-lan/extension.json` 与 `extensions/manifest.json`：`virtual-lan 1.0.0`、`ext-vlan-v1.0.0`、`gamelink-ext-virtual-lan-1.0.0.zip`、最低客户端/服务端 `0.2.5`、平台 `windows` |
| 断言 | `TestQA10_DeployStaticReview/version_metadata_v025` PASS（`t11` 最终文档后复跑见 §4.6）；协议/ALPN/`GLFILE2`/`GLDPAPI2`/角色/端口语义断言未放宽 |

## 4. 最终快照实跑证据

### 4.1 `t11` 本机 Windows 最终快照复跑

环境：Windows 11，Go 1.27.5 windows/amd64（`.tools/go`，`CGO_ENABLED=0`），Node/npm 与 `.tools/bin/wails.exe` 仅用于桌面质量门；无 docker CLI/systemd；命令均在仓库根或 `desktop/` 执行，日志位于 `.tools/tmp/t11/`（忽略）。以下为 `t11` 在最终代码/文档候选树上的实际运行（文档最终定稿后的 QA09/QA10 与文档自检见 §4.6）。

| 实跑项 | 命令（摘要） | 结果 / 证据 |
|---|---|---|
| 根质量门 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**：gofmt ok、go vet ok、`go test ./...` ok（tests 85.798s、server 40.655s、client 16.899s 等）、go build ok；日志 `root-check.log` |
| 桌面质量门 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**：`tsc --noEmit`、vitest **8 文件 / 72 用例 PASS**（8.41s）、vite 生产构建（512ms）、Go gofmt/vet/test ok；日志 `desktop-check.log` |
| 桌面无缓存 Go | `desktop/` 下 `go test ./... -count=1` | **exit 0**：`desktop` 2.313s、`desktop/shell` 0.066s 均 ok（无缓存执行）；日志 `desktop-go-nocache.log` |
| 全量乱序重复 | `scripts/go.ps1 test ./tests -count=2 -shuffle=on` | **exit 0**：`ok tests 167.876s`（含 QA09/QA10/QA11/QA12/QA13、LN-002、旧回归与 Windows 无 `.git` 副本测试；详细顶层 PASS 计数见 QA t9：102×2、0 FAIL/0 SKIP）；日志 `tests-count2-shuffle.log` |
| LN-R024-01 定向压力 | `scripts/go.ps1 test ./tests -run '^TestQA06_AdminAndHostLockRulesClient$' -count=200` | **exit 0**：`ok tests 57.133s`（200 轮）；日志 `qa06-200.log` |
| QA04 压力 | `scripts/go.ps1 test ./tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300` | **exit 0**：`ok tests 115.903s`（300 轮）；日志 `qa04-300.log`（QA t9 的 `-count=500` 242.941s PASS 继承引用） |
| 新增 QA11/12/13 压力 | `scripts/go.ps1 test ./tests -run '^TestQA1[123]_' -count=10 -shuffle=on` | **exit 0**：`ok tests 34.055s`（70 轮用例）；日志 `qa111213-10-shuffle.log` |
| 扩展签名/验签 provider 压力 | `scripts/go.ps1 test ./pkg/extmanifest/... ./cmd/gamelink-extsign/... -count=20` | **exit 0**：extmanifest ok 0.158s、extsign ok 0.664s；日志 `extmanifest-extsign-20.log` |
| helper/打包器压力 | `scripts/go.ps1 test ./extensions/virtual-lan/helper ./extensions/virtual-lan/cmd/vlan-pack -count=5` | **exit 0**：helper ok 5.844s、vlan-pack ok 1.132s（含 Windows 真实命名管道测试）；日志 `helper-pack-5.log` |
| 客户端 VLAN 压力 | `scripts/go.ps1 test ./client -run VLAN -count=5` | **exit 0**：`ok client 55.368s`；日志 `client-vlan-5.log` |
| 服务端 VLAN 压力 | `scripts/go.ps1 test ./server -run VLAN -count=5` | **exit 0**：`ok server 79.969s`；日志 `server-vlan-5.log` |
| 扩展签名/验签/包一致性 | `pwsh -NoProfile -File scripts/extension-release-local.ps1`（生产私钥经 `-key-file`，只签副本）＋ `gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json` | **exit 0**：见 §3.2；`manifest_ok/asset_verified/package_layout_checked=true`，重建 zip 字节 `cdb3…ff2b3`/1,998,714 B 一致；日志 `ext-release-local.log` |
| Linux 交叉（仅编译） | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`：`go build ./...`、`go vet ./...`、逐测试包 `go test -c`；`GOARCH=arm64 go build ./...` | **全部 exit 0**：amd64 build/vet ok、**14 个含测试包全部 `test -c` 成功（14 个 ELF）**；arm64 build ok；日志 `cross-build-amd64.log`、`cross-vet-amd64.log`、`cross-testc-*.log`、`cross-build-arm64.log`；编译产物已清理 |
| 产物只读核对 | `Get-FileHash`、`Get-Item`、`FileVersionInfo`、`extmanifest.VerifyOfficial`/CLI verify | exe 两处一致 16,531,968 B / `e957…f36da3` / PE `0.2.5`/`0.2.5.0`；扩展 zip 1,998,714 B / `cdb3…ff2b3`；见 §3 |

### 4.2 继承引用的独立 QA 证据（`t9`，WSL2 Linux 真实 `-race` 与补充矩阵）

以下为独立 QA `t9` 在最终工作树及其隔离副本上实跑并由 `t11` 核对 QA 报告归档后引用（不是 `t11` 重新运行）：

- **WSL2 Linux 真实 `-race`**（Ubuntu base，Linux 6.18 WSL2，20 vCPU，Go 1.27.5 linux/amd64，gcc/race 可用）：全量 `tests -count=2 -shuffle=on` 100 PASS / 0 FAIL / 2 设计 SKIP；全量 `-race ./tests -count=1` 50 PASS / 1 设计 SKIP / **0 DATA RACE / 0 panic**；QA11/12/13 `-race -count=3` 21 PASS；extmanifest/extsign、扩展 helper/vlan-pack、client/server VLAN、QA06/QA04 定向 `-race` 全 PASS；全部 WSL 日志 `WARNING: DATA RACE`/`^panic:` 0 命中。日志在 WSL `/root/qa-v025-t9-logs/`（仓库外，不归档/不提交）。
- **Windows 无 `.git` 源码副本**（QA 隔离副本）：完整 `go test ./tests -count=1 -v` exit 0，50 顶层 PASS / 0 FAIL / 1 设计 SKIP（副本无 `.tools`/真实候选 zip 的按设计跳过）；QA09 卫生扫描通过；源码副本无 `.git`。`t11` 的全量 `tests -count=2 -shuffle=on` 再次覆盖仓库内无 `.git` 副本测试路径。
- **QA t9 其他实跑**：根/桌面质量门 exit 0；QA06 200/200、QA04 300（141.221s）/500（242.941s）PASS；新增 QA11/12/13 10 轮 shuffle 70/70；provider 压力全 PASS；Linux amd64/arm64 交叉通过；QA 独立重建扩展 zip 与本地产物/签名清单一致；`extensions/virtual-lan` 57 个 helper 测试函数通过（含进程内真实 Windows 命名管道往返/超时/取消、`-race`、Linux stub 交叉构建）；详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13 与各任务完成记录。
- QA 报告范围声明：QA 未读取/打印生产私钥；QA 的 `scripts/extension-release-local.ps1` 未用生产私钥执行，该项本地生产私钥演练由 `t2`/`t11` 完成（见 §2.5/§3.2/§4.1）；真实 GitHub Actions/Release 仍 NOT RUN。

### 4.3 产物/归档/前端与日志自检（`t11`）

- **QA 报告归档完整性**：`tests/QA-REPORT-v0.2.4.md` 的 git blob 哈希等于 `HEAD:tests/QA-REPORT.md` 修改前 blob（`7c1e0671…`），大小 222,607 B、SHA-256 `A3569274…9821B1`；当前报告 §0–§12 未改正文、仅追加 §13。
- **静态文案 diff 独立扫描**：§2.4（0 删除/0 新增错误/日志/诊断 token）；前端质量门 8 文件/72 用例 PASS。
- **扩展确定性重建**：§3.2（重建字节与签名清单一致 1,998,714 B/`cdb3…ff2b3`）。
- **无 `.git` 副本**：`t11` 全量 `tests` 通过（包含 `TestQA09_SourceCopyWithoutGit` 路径）；QA t9 独立副本 50 PASS/1 设计 SKIP 继承引用。
- 证据日志清单（忽略目录 `.tools/tmp/t11/`）：`root-check.log`、`desktop-check.log`、`desktop-go-nocache.log`、`tests-count2-shuffle.log`、`qa06-200.log`、`qa04-300.log`、`qa111213-10-shuffle.log`、`extmanifest-extsign-20.log`、`helper-pack-5.log`、`client-vlan-5.log`、`server-vlan-5.log`、`ext-release-local.log`、`cross-*.log`、`docs-selfcheck.log`、`qa09-qa10-final.log`、`post-commit.txt`。均被 `.gitignore` 忽略，不入库/归档/发布包。

### 4.4 最终文档定稿后的 QA09/QA10 与文档自检（`t11`）

> 本节在全部文档（含本报告、`release.md`/`release-v0.2.5.md`/README/development/architecture 回填）定稿后实跑并回填；同时确认 `git status`/归档/提交前检查。

- **Markdown 文档自检**（`python -X utf8 .tools/tmp/docs-v025/selfcheck.py`，日志 `.tools/tmp/t11/docs-selfcheck.log`）：**exit 0**。扫描 `README.md`、`SECURITY.md` 与 `docs/*.md` 共 **40 个 Markdown**：`fence issues: 0`、`table issues: 0`、`link/anchor issues: 0`、`sensitive issues: 0`；既有合成已知答案向量 3 处（`docs/protocol.md`/`docs/protocol-v2-notes.md`，QA09 精确放行历史内容）不计为敏感问题；本报告新增链接/锚点、发布文档回填与 README/development/architecture/server-retest 修改均通过。
- **最终文档定稿后的 QA09/QA10 定向实跑**（`pwsh -NoProfile -File scripts/go.ps1 test ./tests -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA10_DeployStaticReview|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA09_SourceCopyWithoutGit)$' -count=1 -v`，日志 `.tools/tmp/t11/qa09-qa10-final.log`）：**PASS，exit 0，`ok tests 53.441s`**。
  - `TestQA09_RepositoryHygieneAndSecretScan` **PASS**（1.31s）：`candidates=372 textScanned=356 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=260`（全部为回环/RFC1918/RFC5737/文档示例/版本占位/多播/保留特殊地址/精确测试向量）；5 个官方扩展 JSON 受精确放行，无禁止产物/私钥/真实凭据/本机绝对路径命中。
  - `TestQA10_DeployStaticReview` **PASS**（0.01s）：`dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v025` 全 PASS；`docker_runtime_availability` 记 `DOCKER-UNAVAILABLE`（本机无 docker CLI，设计边界；Docker/systemd 0.2.5 实机仍 NOT RUN）。
  - `TestQA09_SourceCopyWithoutGit` **PASS**（51.98s）：把最终工作树候选（含本报告，无 `.git` 副本）复制到隔离临时目录并做无 `.git` 下构建/测试路径验证；`TestQA09_SecretStoreMagicSync` **PASS**（0.00s）；`TestQA09_OldVersionIncompatible` **PASS**（0.06s）。
  - 归档完整性：`tests/QA-REPORT-v0.2.4.md` 的 git blob 仍等于 `HEAD:tests/QA-REPORT.md` 修改前 blob，未被本报告或提交影响。
- 说明：以上为最终文档定稿后的最终候选树检查；提交后仅生成被忽略的 `dist/` 源码归档/`SHA256SUMS`/交接说明并核对 `git status` 干净（不改变任何受控文件内容），详见 `.tools/tmp/t11/post-commit.txt` 与 `dist/RETEST-HANDOFF-v0.2.5.md`。

## 5. 未实跑边界（NOT RUN，不得写成已通过）

1. **真实 GitHub Actions / Release / 在线下载**：`workflow_dispatch` 实际触发、`EXT_VLAN_SIGNING_KEY` Secret 在 GitHub runner 注入、`windows-latest` 上 Go 工具链引导/扩展构建、真实重签/验签、创建或更新独立 Release `ext-vlan-v1.0.0` 并上传 `gamelink-ext-virtual-lan-1.0.0.zip`/`extensions-manifest.json`、把已签名清单提交到 `main`、真实 `raw.githubusercontent.com` 固定 URL 获取清单、真实 GitHub Releases 资产下载/重定向/证书链——**均 NOT RUN**，由 captain 发布阶段执行并在 GitHub 侧核验后回填。本机仅离线验签、本地确定性重建 zip、静态审计 workflow 与本机忽略私钥的本地演练（未写 Secret、未触发远端、未推送、未创建 Release）。
2. **真实 Windows 内核/系统行为**：Wintun 0.14.1 驱动签名加载/`GameLink VLAN` 适配器实际创建/静态 IPv4/MTU/跃点生效/IPv6 绑定禁用；`GameLinkVlanHelper` 以 `LocalSystem` 真实 SCM 安装/启动/停止/升级/卸载；UAC 弹窗/同意/取消；`New-NetFirewallRule`/网络位置 Private 实际生效与清理；服务上下文命名管道 ACL 跨用户隔离；休眠/唤醒/网络变化恢复；桌面崩溃自动清理/重连——**全部 NOT RUN**（仅 provider fake/命令生成/Windows 测试进程内真实命名管道与人工清单覆盖）。
3. **真实双机**：两台 Windows 经中继的 IPv4 单播/子网广播/受限广播/mDNS(5353)/SSDP(1900)/实际游戏局域网发现、真实隔离/慢目标——**NOT RUN**（本机仅真实 server+client 进程内多实例）。
4. **真实桌面 exe / WebView2 / 人工 UI**：未启动 `dist/GameLink.exe`；未做真实窗口目视、托盘/关闭弹窗、扩展页滚动/UAC 对话框/SmartScreen、真实 helper 与桌面端到端；exe 未签名、未做 Authenticode；前端 jsdom+Mock 72 用例不等同真实 UI。
5. **外部独立 Linux / 高配云主机 / 公网 / WAN / NAT / 长稳**：WSL2 是同一开发机上的虚拟化 Linux（真实内核+race detector），不能替代外部独立主机多轮完整 `-race`/长稳/公网/NAT/弱网复测；**Windows 原生 `-race` 未执行**（工具链 `CGO_ENABLED=0`，未用 mingw 强跑）。
6. **Docker / systemd 实机**：本机无 `docker` CLI（QA10 记 `DOCKER-UNAVAILABLE`）；未构建/运行 0.2.5 镜像、未验证容器健康检查/systemd 0.2.5 单元实机、未实测 v0.2.4→v0.2.5 保数据升级（含 `vlan` 状态）；Linux 交叉编译只证明可构建。见 [`server-retest-v0.2.5.md`](server-retest-v0.2.5.md) A/B/C/D。
7. **外部生产私钥治理审计**：GitHub Secret 仓库级权限/环境审批/分支保护、runner 日志脱敏、外部泄露扫描、`wintun.net` 下载与 runner Authenticode 链校验需在 GitHub 侧核验（NOT RUN）；生产私钥内容从未被读取打印进本报告/仓库/日志，仅存于本机忽略文件 `.tools/keys/ext-vlan-signing-key.b64` 与待 captain 写入的 GitHub Secret。
8. **LN-R024-01 外部独立主机复测、独立 QA 之外的外部 Linux 复测**：仍待外部测试方按 `server-retest-v0.2.5.md` 交回；交回前不宣称外部通过（本机/WSL2 证据仅本机范围）。
9. **最终发布冻结（captain）**：annotated `v0.2.5` 标签、`main`/标签推送、GitHub Release `v0.2.5` 上传、`EXT_VLAN_SIGNING_KEY` Secret 写入、`extension-release.yml` 真实触发与 GitHub 侧签名/资产/在线 raw URL 核验、外部测试交付与 GitHub 结果回填——**均未由 `t11` 执行**；`t11` 只完成本地最终集成、候选归档/校验清单/交接说明与提交。

## 6. 缺陷状态与已知限制

- **阻断缺陷**：`t11` 最终集成范围内未发现阻断发布的产品缺陷。独立 QA t9 过程中发现的失败均为 QA 测试自身同步问题（版本断言/白名单/测试用公网向量/副本日志位置），已由 QA 在 `tests/` 内修正并实跑通过；未发现需要回退/阻断的产品问题。
- **LN-R024-01**：测试侧跨客户端快照同步缺口已修复并审计（仅 `tests/`），本机 QA06 `-count=200`、QA04 `-count=300` 与 QA t9 300/500、WSL2 race 通过；外部独立复测仍是关闭依据。
- **LN-R023-02**：低风险既有边界（Linux 临时端口与回环监听冲突）运行时未改；使用建议（`external_port` 避开临时端口范围，优先固定低位或 `20000–29999`）保留于 FAQ/发布说明；不是 v0.2.5 阻断项。
- **v0.2.5 已知限制**：仅 Windows 官方扩展 `virtual-lan 1.0.0`；仅 IPv4 RFC1918 `/16../29` 私网 L3，无 IPv6/ARP/L2/DHCP/DNS/默认网关/出口/NAT/ICMP 代答/公网转发；全局单房间、访客不可加入、广播/组播仅同房间在线持租约者间扇出且不回发送者；租约无过期、离线保留占容量；每网络 ≤4 房间、每房间 ≤64 租约；数据面 QUIC DATAGRAM 不可靠/分片丢一片整包丢弃；服务端可见 VLAN IPv4 明文（非端到端加密）；扩展仅从官方已签清单指定的 GitHub Releases 在线下载、仅手动操作、不自动更新/不降级、不支持离线/第三方源/镜像；扩展包/helper/主 exe 未做 Authenticode 代码签名（首次运行可能触发 SmartScreen；`wintun.dll` 为官方 0.14.1 签名 `WireGuard LLC`）；`GameLinkVlanHelper` 自动启动 `LocalSystem`，停用保留服务与文件、卸载不可逆；帮助/扩展真实行为仍须人工清单与外部复测。
- **降级注意**：v0.2.4 旧服务端读取含 `vlan` 的新 `state_file` 会在下次保存丢弃 VLAN 数据；回退旧版前先备份并接受 VLAN 数据丢失（[release-v0.2.5.md](release-v0.2.5.md) §1.3、[virtual-lan.md](virtual-lan.md) §8）。v0.1.x 配置/状态/邀请码仍不兼容。

## 7. captain 冻结与发布交接清单

**本地候选（`t11` 交付，`dist/` 被忽略不提交；详见 §3）**：

- `dist/GameLink.exe`：16,531,968 B / `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3`（未签名、未启动；与 `desktop/build/bin/GameLink.exe` 相同）。
- `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`：1,998,714 B / `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`（与已签名清单“生产公钥验签 + 本地重建”一致；独立 Release `ext-vlan-v1.0.0` 资产）。
- `dist/game-link-v0.2.5-source.tar.gz`、`dist/game-link-v0.2.5-source.zip`（顶层 `game-link-0.2.5/`）、`dist/SHA256SUMS`（三行主资产校验）、`dist/RETEST-HANDOFF-v0.2.5.md`：由 `t11` 在最终提交上生成候选；实际大小/哈希/受控文件数/最终提交 SHA 见 `dist/SHA256SUMS` 与交接说明，不内嵌于归档文档。
- 仓库/归档内：`extensions/manifest.json`（已签名；`VerifyOfficial` 通过）、`extensions/schema/*.json`、`extensions/README.md`、`extensions/virtual-lan/**`、`pkg/extmanifest/**`、`.github/workflows/extension-release.yml`、`cmd/gamelink-extsign`、`scripts/extension-release-local.ps1`、本报告、`docs/release*.md`、`tests/QA-REPORT.md` §13 与归档 `QA-REPORT-v0.2.4.md`。

**发布步骤（captain；均未由 `t11` 执行）**：

1. **核对本地候选**：`git log -1` 与 `git status --short`（干净）；`Get-FileHash` 核对 exe/扩展 zip；按 `dist/SHA256SUMS` 核对 exe/归档；确认 `dist/RETEST-HANDOFF-v0.2.5.md` 记录的提交哈希为本提交。
2. **Git 冻结**：在该最终提交创建 annotated `v0.2.5` 标签；`git push origin main` 与 `git push origin v0.2.5`（仓库当前无远端，由 captain 配置/执行）；不要移动/重写已冻结提交。
3. **主程序 GitHub Release `v0.2.5`**：上传 `GameLink.exe`（未签名，说明 SmartScreen 风险）、`game-link-v0.2.5-source.tar.gz`、`game-link-v0.2.5-source.zip`、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.5.md`（以及可选的 `release-v0.2.5.md`/本报告副本）；上传后用下载的实际文件复核 `SHA256SUMS` 与 exe/archive 大小/哈希。独立扩展 zip 不上传到主 Release（其在 `ext-vlan-v1.0.0`）。
4. **扩展签名发布（`EXT_VLAN_SIGNING_KEY`）**：读取本机被忽略文件 `.tools/keys/ext-vlan-signing-key.b64`（标准 base64 的 32 字节 Ed25519 种子 + 换行；内容不得打印/粘贴到日志或消息），通过 GitHub API/`gh secret set EXT_VLAN_SIGNING_KEY` 写入仓库 Actions Secret；确认 `main` 已包含本最终提交后再触发 `.github/workflows/extension-release.yml`：建议先以 `dry_run=true` 演练，再以默认输入 `version=1.0.0`、`release_tag=ext-vlan-v1.0.0`、`min_client_version=0.2.5`、`min_server_version=0.2.5`、`dry_run=false` 正式运行。
5. **核验扩展 Release/清单**：确认独立 Release `ext-vlan-v1.0.0` 存在且含 `gamelink-ext-virtual-lan-1.0.0.zip`（若 CI 工具链重建字节与本地一致应为 1,998,714 B / `cdb3…ff2b3`；若 CI 重建字节不同，workflow 会用 CI 实际 size/SHA-256 重签并提交新 `extensions/manifest.json`，以 `main` 上新清单与 Release 实际资产为准）及 `extensions-manifest.json`；核验 `main` 上 `extensions/manifest.json` 为最新已签名清单、raw URL 可拉取、用内嵌生产公钥可验签、清单 size/SHA-256 与 Release 下载 zip 一致；若 `main` 分支保护阻止 `github-actions[bot]` 推送，按保护规则处理并重跑/手动合并（不得绕过保护）。
6. **交付外部 Linux 复测**：将最终提交哈希、`dist/game-link-v0.2.5-source.tar.gz`/`.zip`、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.5.md`、本报告、`tests/QA-REPORT.md`、`docs/release-v0.2.5.md`、`docs/release.md`、`docs/server-retest-v0.2.5.md` 交给测试方；按 `server-retest-v0.2.5.md` 阶段 A/B/C/D 执行并收回报告；未交回前不宣称外部通过。
7. **Windows 人工验证**：按 `extensions/virtual-lan/docs/MANUAL_VERIFICATION.md` M1–M8 在两台真实 Windows 上记录真实 Wintun/SCM/UAC/防火墙/双机广播/mDNS/SSDP/休眠/崩溃清理/更新卸载证据，配合只读 `scripts/manual-verify.ps1` 收集；结果如实回填，不预填 PASS。
8. **发布后回填**：GitHub 侧真实 Actions/Release/在线下载结果写回 `release.md`/`release-v0.2.5.md` 与 QA/验收记录（仅追加证据，不改历史结论）；不打印/泄露 Secret 或私钥；如 `wintun.net` 下载或 runner Authenticode 校验在 GitHub 环境异常，先记录并评估受控替代（`-WintunArchive` 缓存、`-SkipSignatureCheck` 仅在受控环境且仍需哈希固定），不得悄悄放宽校验。

**风险/边界提示**：真实 Actions 未运行，runner 的 Go 1.27.5 引导、`wintun.net` 可达性、Authenticode 链、`gh`/分支保护/contents:write 均需发布时核验；`GITHUB_TOKEN` 推送的提交不触发新 CI，提交带 `[skip ci]`；“扩展 zip 不在主 SHA256SUMS”是刻意设计（扩展由已签名清单固定且独立 Release）。外部独立 Linux/LN-R024-01 复测与 Windows 人工 M1–M8 仍是未关闭的验收边界。

## 8. `t11` 提交记录与验收对照

- **`t11` 受控改动**：新增 `docs/final-acceptance-v0.2.5.md`；回填 `docs/release.md`（§1.1/§2.2/§4.3/§5/§7 等）、`docs/release-v0.2.5.md`（发布状态/产物表/边界/链接）、`README.md`（最终验收链接）、`docs/development.md`（当前文档/职责状态）、`docs/architecture.md`（验证边界状态）、`docs/server-retest-v0.2.5.md`（校验清单状态措辞）；修复 `.gitattributes`（两份第三方许可证打包输入保留 CRLF 原始字节，见 §2.1）；清理 `dist/` 旧 v0.2.4 文件与忽略临时残留；提交后在最终提交上生成 `dist/` v0.2.5 源码归档/`SHA256SUMS`/交接说明候选。未改产品实现、测试、部署、技术契约与归档正文；未执行 tag/push/Secret/workflow/Release。
- **最终提交**：全部受控改动提交到 `main`，提交信息 `release: Game Link 0.2.5 (official extension framework, virtual-lan Wintun helper, optional VLAN server/client, LN-R024-01 test sync, copy cleanup, QA/docs/release candidate)`；最终提交 SHA 与提交后 `git status`/标签/`dist/` 清单核对记录于 `.tools/tmp/t11/post-commit.txt` 与 `dist/RETEST-HANDOFF-v0.2.5.md`（本报告不内嵌提交/归档自身哈希）。
- **验收对照**：

| 任务要求 | 状态 / 证据 |
|---|---|
| 全量审查 v0.2.4..最终候选（协议/服务端/客户端/扩展/桌面/文案/LN-R024-01/签名清单/文档 QA 一致性/无密钥或本机路径/版本与交叉构建） | ✅ §2、§3.4、QA 报告 §13、§4 复跑；未发现阻断产品缺陷 |
| 复核实测（根/桌面质量门、桌面无缓存 Go、全量乱序、QA06/QA04、VLAN/扩展多轮、QA09/10、无 `.git` 副本、Linux 交叉、exe/zip/清单/签名校验） | ✅ §4.1/§4.2/§4.3/§4.4；WSL2 race 等外部证据继承 QA t9 并明确标注 |
| `dist/` 清理旧 v0.2.4/校验/交接/兼容、保留 v0.2.5 exe 与扩展候选、清理忽略临时残留、生成候选源码归档/`SHA256SUMS`/交接说明 | ✅ §3、§4.4；最终文件以 `dist/` 清单与 `SHA256SUMS` 为准 |
| 编写 `docs/final-acceptance-v0.2.5.md`，回填 release 文档/README/索引状态与链接，QA 报告归档保持一致，QA09/10/文档自检通过 | ✅ 本报告、§2.6、§4.4；`tests/QA-REPORT-v0.2.4.md` blob 不变 |
| 提交全部最终改动到 `main`、工作区干净；不 tag/不推送/不写 secret/不触发 workflow/不创建 Release | ✅ §8；post-commit 记录 |
| 向 captain 报告最终 commit、exe/扩展候选 SHA/大小、测试结果、NOT RUN 边界与发布清单 | ✅ 交付报告（含 Secret 名称/格式、私钥本地相对路径、workflow 输入 `version`/`release_tag`/`min_client_version`/`min_server_version`/`dry_run`、资产命名、扩展 Release `ext-vlan-v1.0.0` 与主 Release 步骤） |
