# Game Link（鸽链）v0.2.5 发布说明与升级指南

> **历史归档注记（v0.2.6 时添加，2026-12-27）**：本文是 **v0.2.5 功能版本的发布说明原文**，仅作历史记录，**原文不重写、不适用于 v0.2.6**。当前版本为 **v0.2.6**（稳定性与测试可靠性补丁：CI 桌面集成测试临时路径 CI-01、client 测试端口分配器 LN-R025-01、失败错误帧交付加固 LN-R025-02、高负载 VLAN 重连数据面就绪顺序 LN-R025-03、CLI VLAN 文档更正 LN-R025-04、完整交付资产与 Docker 复测建议 LN-R025-05/06；协议仍 `gamelink/2`；服务端 `0.2.6`、桌面 `0.2.6`、客户端核心/CLI `2.0.6`、官方扩展 `virtual-lan 1.0.0` 保持不变、不重发）。当前文档见 [`release-v0.2.6.md`](release-v0.2.6.md)、[`release.md`](release.md)（v0.2.6 候选清单）、[`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)、[`development.md`](development.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14。**已知原文错误（LN-R025-04）**：本文 §3.2 末条“CLI 未新增 VLAN 子命令”的表述不准确——实际 `gamelink-client 2.0.5` 与 `2.0.6` 已含 `vlan capabilities/status/refresh/rooms/room/create/update/delete/join/leave/lease/stats/listen` 子命令；v0.2.6 当前文档已更正（见 [`release-v0.2.6.md`](release-v0.2.6.md) §3.3 与 [`development.md`](development.md) §5.2），本文保留原样仅作历史。**外部复测事实（仓库外 `retest-report-v0.2.5.md` 摘要）**：A1/A2/A4/A5/C 为 0.2.5 系统级 PASS；A3.1 完整 `-race` 8 轮中 5 PASS/3 FAIL（暴露 LN-R025-01/02/03，均已在 v0.2.6 修复）；B Docker 因外部测试机出口无法访问 `gcr.io`/`proxy.golang.org` 而 BLOCKED；D/W NOT RUN；LN-R024-01 与 LN-R023-01 因 A3.1 未全绿未正式关闭，待 v0.2.6 外部完整多轮 `-race` 全绿。本文中“GitHub Actions/Release 待 captain”“外部复测尚未执行”等表述为 v0.2.5 发布期的历史状态；v0.2.5 最终冻结/发布与扩展 Release `ext-vlan-v1.0.0` 已由 captain 完成（详见本文状态段与 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md) 顶部注记）。**v0.2.6 的 GitHub Actions 全部 job、v0.2.6 Release、外部 Linux 完整多轮 `-race`、Docker/systemd 0.2.6 实机与 Windows 真实行为尚未实跑，不预填通过。** 本文中的版本号、产物大小/SHA-256（exe `e9573813…36da3`/16,531,968 B、扩展 zip `cdb3…ff2b3`/1,998,714 B）、验证数字与结论均属 v0.2.5，不得当作 v0.2.6 校验值或结论。

> **版本**：`0.2.5`（**功能版本**：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、界面静态文案精简；协议仍为 `gamelink/2`；服务端 `0.2.5`、桌面 `0.2.5`（PE 固定 `0.2.5.0`）、客户端核心/CLI `2.0.5`）　**日期**：2026-12-27（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户、部署者与升级者的 v0.2.5 简版发布说明；完整发布清单、交付物位置、已执行证据、未实跑边界与检查表见 [`release.md`](release.md)。扩展与虚拟局域网的上手步骤见用户手册 [`extensions-vlan-guide.md`](extensions-vlan-guide.md)；技术契约见 [`extensions.md`](extensions.md)（清单签名/包校验/安装行为/发布流水线）与 [`virtual-lan.md`](virtual-lan.md)（VLAN 协议/权限/数据面/helper IPC）；客户端核心 API 见 [`client-v2-api.md`](client-v2-api.md) §20；桌面端构建与实现见 [`desktop/README.md`](../desktop/README.md)；虚拟局域网扩展源码与人工清单见 [`extensions/virtual-lan/README.md`](../extensions/virtual-lan/README.md) 与 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)；独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13；Linux 聚焦复测任务书见 [`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)。v0.2.4 及更早的发布说明/验收报告/复测任务书已归档并在顶部加历史注记。
>
> 文中所有地址、域名、密钥、指纹、邀请码、扩展包摘要均为占位符、公开值或本次发布产物实测值；**不要在真实部署中照抄任何示例密钥/邀请码**。
>
> **发布状态（已由 captain 冻结并发布）**：实现、独立 QA（`t9`，PASS）、文档（`t10`）、最终集成（`t11`，见 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md)）与 captain 发布均已完结。captain 已通过 GitHub API 写入仓库 Actions Secret `EXT_VLAN_SIGNING_KEY`，真实触发 `.github/workflows/extension-release.yml`：`dry_run=true`（run `51997185065`）与正式运行（run `51997467696`）均 **success**；独立 Release **`ext-vlan-v1.0.0`** 已发布（assets：`gamelink-ext-virtual-lan-1.0.0.zip` 1,998,714 B / `cdb3cd3d…ff2b3`、`extensions-manifest.json` 819 B），`github-actions[bot]` 已将重签后的 `extensions/manifest.json`（签名 `fb70f2c5…cca03`）提交到 `main`（`9e9f5ab`）。captain 已在线拉取 `raw.githubusercontent.com` 签名清单（SHA-256 `54cdf96a…bfb8a3`）并下载 Release 资产，以内嵌生产公钥验签/校验通过（`manifest_ok=true`、`asset_verified=true`、`package_layout_checked=true`）。captain 已在最终发布提交上创建 annotated `v0.2.5` 标签、重新生成并冻结 v0.2.5 源码归档/新版 `dist/SHA256SUMS`/`dist/RETEST-HANDOFF-v0.2.5.md`，并创建主程序 GitHub Release `v0.2.5` 上传 exe、源码归档、校验清单与交接说明。**仍为 NOT RUN**：真实 Wintun/SCM/UAC/防火墙/网络位置生效/双机发现/休眠、真实 exe/WebView2 人工交互、外部独立 Linux/云主机/公网、Windows 原生 `-race`、Docker/systemd 实机与 v0.2.4→v0.2.5 升级、外部 LN-R024-01 复测。本文档中关于“GitHub Actions/Release 尚未执行、待 captain 冻结”的正文句子为 t11 交付时快照，以本状态与 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md) 顶部注记为准；归档自身哈希只写入随附校验文件/交接说明，不内嵌于会被归档的文档。

## 1. 本版要点

v0.2.5 是 v0.2.4 之后的**功能版本**，同时包含测试同步修复与界面文案精简。协议仍是 `gamelink/2`（`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`）、`GLI2` 邀请码、配置/状态 `version: 2`、`GLFILE2` 测试回退容器、`GLDPAPI2` Windows 生产密文、既有角色/权限/邀请/隧道/锁/配额与部署默认端口（Docker **8443/udp**、systemd **443/udp**）全部保持；v0.2.5 **新增**可选 VLAN 能力与官方扩展框架。

| 主题 | 内容 | 用户可见变化 | 验证范围与边界 |
|---|---|---|---|
| **官方扩展框架与扩展页** | 固定官方来源：`extensions/manifest.json`（仓库 `main`）经 **Ed25519** 签名；客户端只信内嵌官方公钥常量；下载只从已签名 `download_url` 指向的官方 GitHub Releases 资产；包校验 **SHA-256 + 大小 + zip 白名单结构 + `extension.json` 与签名条目一致**后才原子解压安装；**仅用户手动点击**安装/更新/启用/停用/卸载，不后台自动更新、不降级、不支持离线包/第三方源/镜像；失败保留旧版本并原样报错；扩展日志原样保留（最多 300 条） | 侧边栏新增「扩展」；有更新时可更新徽标；扩展卡片显示版本/大小/状态/下载进度与取消；仅 Windows | 自动化：`pkg/extmanifest`/`cmd/gamelink-extsign` 单测与 `-count=20`、桌面 `ext_manager_test.go`（验签/篡改/错误密钥/坏包/更新回滚/卸载失败保留）、前端 `extensions.test.tsx` 5 用例、独立 QA11（生产公钥验签、清单/包篡改/错误密钥/六类恶意 zip 拒绝、workflow 静态审计）。**真实 GitHub Actions/Release 在线下载 NOT RUN** |
| **Windows 虚拟局域网扩展 `virtual-lan 1.0.0`** | 独立 helper/服务 `GameLinkVlanHelper`（自动启动、`LocalSystem`）+ Wintun **L3 TUN** 适配器 `GameLink VLAN`；受保护命名管道 IPC（仅 SYSTEM/Administrators/登记用户 SID）；房间/子网（RFC1918 `/16../29`）/自动池/可选静态范围；自动=最小空闲 IP、静态=请求范围内未占用 IP；全局单房间；每网络 ≤4 房间、每房间 ≤64 租约（含离线保留）；单播/子网广播/受限广播 `255.255.255.255`/组播 `224.0.0.0/4`（含 mDNS 5353、SSDP 1900）仅在**同房间在线持租约者**间转发、不回发送者；**IPv4 only、无 IPv6/ARP/DHCP/DNS/默认网关/NAT/ICMP 代答/公网转发**；防火墙仅 Private + `GameLink VLAN` + 房间子网，默认 4 条规则 | 扩展页安装后由房主/管理员建房间；房主/管理员/玩家自动或静态加入；访客只读不可加入；扩展页显示本机租约、房间/成员租约、helper/适配器/规则/计数/原始错误；首次启用/更新/卸载走 UAC，停用不发 UAC | 自动化：helper 57 个测试函数（Windows 真实命名管道、fake SCM/UAC/防火墙/netsh/Wintun 命令生成与数据面策略）、桌面扩展 fake 流程、客户端+真实服务端 VLAN 集成、QA12（权限/校验/租约/转发/隔离/重启/降级/踢出/删网）、QA13（helper 策略/命令核对）。**真实 Wintun 驱动加载、SCM 服务、UAC 弹窗、防火墙实际生效、双机广播/mDNS/SSDP、休眠恢复均为 NOT RUN**（人工清单 M1–M8） |
| **服务端 `gamelink/2` 可选 VLAN 能力** | 新客户端 `HELLO.capabilities=["vlan"]`；服务端 `SERVER_HELLO.capabilities/vlan` 通告（默认开启，不新增端口/配置字段），`CAPABILITY_QUERY` 复核；VLAN 消息 `0x21..0x27`（响应 `0xA1..0xA7`）与 `EVENT_VLAN_STATE 0x48`；房间/租约持久化到 `state_file` v2 可选字段 `vlan`（无 VLAN 数据时省略，状态形状与 v0.2.4 相同）；服务端强制角色、隔离、入向限速（每连接 1000 包/s、4 MiB/s；每房间 5000 包/s、32 MiB/s，默认值）、有界重组（64 未完成、5 秒超时）；租约无过期，断线/重启保留，踢出/降级访客/离开/删房/删网清理 | 服务端与客户端都升级到 0.2.5 才能启用 VLAN；旧服务端或缺能力时扩展页显示「需要升级服务端」并拒绝启用；旧客户端行为不变 | 自动化：`server -run VLAN -count=5`、`client -run VLAN -count=5`（含真实服务端集成/旧服务端仿制/CLI 端到端）、QA12；WSL2 Linux `-race`。Docker/systemd 0.2.5 实机冒烟与外部 Linux 复测 **NOT RUN**（见复测任务书） |
| **LN-R024-01 测试同步修复** | 交叉客户端测试在房主/管理员改变锁或启停后、以及加入/改角色/预检/踢出等操作前，改为等待 actor 自己的**公开快照**满足完整条件（锁级别/actor/enabled/offline 等）再断言；并修复 QA05 TCP 回环监听就绪窗口。**未改产品/client 运行时实现、未弱化断言** | 无用户可见行为变化 | Windows：QA06 `-count=200` **200/200**、QA04 `-count=300/500` PASS、全量 `-count=2 -shuffle=on` 最终树两轮各 102 PASS / 0 FAIL；WSL2 Linux：QA06 200/200、QA04 50/50、全量 race 与 race+shuffle 全 PASS、0 DATA RACE。详见 QA 报告 §13.5 |
| **静态界面文案精简** | 16 个既有 UI 源文件精简说明性文案与非错误 toast；**日志行/日志原文、复制格式、错误/诊断、全部安全/不可逆确认（删除/撤销/移出/改角色/关闭行为等）保留**；同步 7 处非错误 toast 测试期望 | 界面文字更简短；安全提示与错误仍完整 | `tsc --noEmit`、vitest 8 文件 72 用例、vite 生产构建 PASS；QA 逐行对比无错误/日志/诊断 token 删改（QA 报告 §13.4）；未做真实窗口人工目视 |
| **版本元数据与发布流水线** | 服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`；`deploy/Dockerfile ARG VERSION=0.2.5`、CI `--build-arg VERSION=0.2.5`；新增 `.github/workflows/extension-release.yml`（`workflow_dispatch`，构建→Secret 签名→验签→独立 Release `ext-vlan-v1.0.0`→提交签名清单到 `main`）、`cmd/gamelink-extsign`、`scripts/extension-release-local.ps1`、`extensions/manifest.json` 与 schema | 「关于」显示 `0.2.5`；`gamelink-server version` 输出 `gamelink-server 0.2.5 (protocol v2)`；CLI `2.0.5` | QA10 `version_metadata_v025` PASS；生产公钥签名在离线/本地验证通过；workflow dry-run 与正式运行均 **success**，独立 Release `ext-vlan-v1.0.0` 已发布并经 captain 在线核验 |

### 1.1 新增错误码与提示（摘要）

- **VLAN 业务错误码**（`error.code`，客户端 `ErrorText` 已映射中文；`docs/virtual-lan.md` §6.3）：`VLAN_UNSUPPORTED`、`VLAN_ROOM_NOT_FOUND`、`VLAN_ROOM_LIMIT`、`VLAN_ROOM_NAME_CONFLICT`、`VLAN_SUBNET_CONFLICT`、`VLAN_INVALID_SUBNET`、`VLAN_INVALID_RANGE`、`VLAN_NOT_JOINED`、`VLAN_ALREADY_JOINED`、`VLAN_POOL_EXHAUSTED`、`VLAN_LEASE_LIMIT`、`VLAN_IP_CONFLICT`、`VLAN_IP_NOT_ALLOWED`。权限不足沿用 `FORBIDDEN`，字段格式错误用 `BAD_REQUEST`。
- **旧服务端/未启用**：客户端把 `VLAN_UNSUPPORTED`、`UNSUPPORTED_MESSAGE`（旧服务端对未知 `CAPABILITY_QUERY`/VLAN 请求的响应）视为「服务端不支持 VLAN」的非终态提示；扩展页显示「需要升级服务端」，不发送 VLAN 请求、不启用 helper；连接与既有映射保持可用。
- **扩展错误**（`pkg/extmanifest` 哨兵与桌面原始错误）：签名/信封问题（`ErrInvalidSignature`、`ErrNotCanonical`、`ErrInvalidEnvelope`、`ErrUnsupportedSchema`、`ErrInvalidPayload`、`ErrNoOfficialKey`）、版本不兼容（`ErrIncompatibleClient`/`ErrIncompatibleServer`）、包问题（`ErrPackageSizeMismatch`、`ErrPackageHashMismatch`、`ErrInvalidPackage`、`ErrInvalidPackageMetadata`、`ErrPackageMismatch`）；桌面保留具体错误与扩展日志原文，不在文案精简中改写。
- **helper IPC 错误码**（`CODE: message` 原样展示）：`BAD_REQUEST`、`UNSUPPORTED_OP`、`NOT_ENABLED`、`INVALID_CONFIG`、`ADAPTER_ERROR`、`FIREWALL_ERROR`、`INTERNAL`。

### 1.2 版本标识（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.5 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.5 (protocol v2)` | `cmd/gamelink-server` `defaultVersion="0.2.5"`；`server/` 新增 VLAN 控制面/数据面/持久化；`deploy/Dockerfile` `ARG VERSION=0.2.5`；CI Docker 作业 `--build-arg VERSION=0.2.5` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.5 (gamelink/2, ALPN gamelink/2)` | `client.ClientVersion="2.0.5"`；`--help` 首行 `gamelink-client 2.0.5 — Game Link（鸽链）v0.2.5 客户端核心命令行（gamelink/2）`；HELLO 上报协议 `2`、客户端版本 `2.0.5`，并发送 `capabilities:["vlan"]`；协议常量仍 `ProtocolVersion=2`/ALPN `gamelink/2`/`DatagramVersion=2` |
| `GameLink.exe` | PE `FileVersion`/`ProductVersion=0.2.5`（原始数值/固定版本 `0.2.5.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端` | `desktop/wails.json` `productVersion=0.2.5`、`desktop/build/windows/info.json` 固定 `0.2.5.0`/`0804`/`0409` 均 `0.2.5`、`desktop/backend.go` `appVersion="0.2.5"`、前端 `package.json`/`package-lock.json` `0.2.5`；Wails v2.17.4 构建，未签名；经本地 `replace ../` 编入 client `2.0.5` |
| 扩展 `virtual-lan` | `1.0.0`（`extension.json` 与 `extensions/manifest.json` 条目一致）；helper `gamelink-vlan-helper.exe`（`helperVersion=1.0.0`）、服务 `GameLinkVlanHelper`、适配器 `GameLink VLAN`、`wintun.dll` 官方 **Wintun 0.14.1**（Authenticode `Valid (WireGuard LLC)`） | 独立 Release tag `ext-vlan-v1.0.0`，资产 `gamelink-ext-virtual-lan-1.0.0.zip`；`min_client_version`/`min_server_version=0.2.5`；仅 `windows` |

### 1.3 升级兼容性

- **v0.2.0/v0.2.1/v0.2.2/v0.2.3/v0.2.4 → v0.2.5 兼容（保数据升级）**：服务端（Docker 镜像或 systemd 二进制）与所有客户端（`GameLink.exe`、CLI `2.0.5`）一起替换到 `0.2.5`，**保留** v2 配置、证书/私钥、`state_file` 与客户端数据（`GLDPAPI2`、测试回退 `GLFILE2` 不变）。无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。Docker 默认仍 8443/udp、systemd 仍 443/udp；**不新增监听端口、不新增必填配置字段**。v0.2.4 的 `state_file`（无 `vlan` 字段或 `"vlan":null`）被 v0.2.5 正常加载并视为无 VLAN 数据；首次创建房间/租约后状态文件才会出现可选 `vlan` 字段。
- **启用 VLAN 需要服务端与桌面都 ≥ 0.2.5**：v0.2.5 桌面可连接 v0.2.4 及更旧服务端，既有端口映射/邀请/角色继续工作，但扩展页会提示「需要升级服务端」并拒绝启用虚拟局域网（客户端以服务端能力通告为准；旧服务端对 `CAPABILITY_QUERY` 返回 `UNSUPPORTED_MESSAGE`）。旧版客户端连接 v0.2.5 服务端不受影响（不发送 `"vlan"` 能力，不收 VLAN 事件）。要使用官方扩展与虚拟局域网，请把**中继服务端、桌面客户端、扩展包**都升级到 v0.2.5/1.0.0。
- **回退/降级警告**：v0.2.4 及更旧服务端读取含 `vlan` 字段的新状态文件时会忽略未知字段，并在其下次保存时**丢弃 VLAN 房间/租约**。回退旧二进制前必须备份并接受 VLAN 数据丢失；请先停掉服务端、备份 `state_file`，不要用旧版本对含 VLAN 数据的状态文件做写入。协议/旧端口映射/邀请/角色/锁/配额不受影响。
- **v0.1.x 仍不兼容**：协议、邀请码、v2 配置/状态与密钥容器自 v0.2.0 起已更换；旧 v1 数据/`GLI1`/旧密钥与证书不迁移，必须备份归档 → 用 v0.2.5 **全新 `init`** → 清空旧客户端数据 → 重新固定新指纹/建网/分发 `GLI2` 邀请码。详见 [`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节与 [README](../README.md)。

## 2. 产物、校验值与获取方式

> 预构建产物不在 git 内（`dist/`、`*.exe`、`*.zip` 被 `.gitignore` 忽略）；`dist/GameLink.exe`、扩展 zip、v0.2.5 源码归档、`dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.5.md` 已由 captain 冻结发布；主程序发布资产已上传 GitHub Release `v0.2.5`（`GameLink.exe`、两份源码归档、`SHA256SUMS`、交接说明），扩展 zip 位于独立 Release `ext-vlan-v1.0.0`。以下为本机实测且已冻结的发布值；源码归档自身哈希只写入随附校验文件/交接说明，不写进本文。

| 产物 | 位置 | 大小（字节） | SHA-256 | 状态 |
|---|---|---|---|---|
| Windows 桌面客户端 | `dist/GameLink.exe`（与 `desktop/build/bin/GameLink.exe` 字节一致） | **16,531,968**（约 15.77 MB） | `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3` | 已冻结并作为主程序 GitHub Release `v0.2.5` 资产发布；**未启动 exe、未做代码签名、未绕过 SmartScreen** |
| 官方扩展包 `virtual-lan 1.0.0` | `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（不提交） | **1,998,714** | `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3` | 已由 GitHub Actions 正式运行（`51997467696`）构建/签名/上传独立 Release `ext-vlan-v1.0.0`；captain 在线下载核对大小/SHA-256 一致并验签通过；与本地确定性候选一致 |
| 官方签名清单 | `extensions/manifest.json`（仓库 `main` 已签名） | 819 B | 签名 `fb70f2c5…cca03`（Ed25519；生产公钥见 `pkg/extmanifest/official_key.go`） | 由 `github-actions[bot]` 在提交 `9e9f5ab` 更新到 `main`；`VerifyOfficial` 通过；captain 在线拉取 raw URL 清单 SHA-256 `54cdf96a…bfb8a3` 并用内嵌生产公钥验签/包校验通过 |
| 服务端 / 客户端 CLI | 由源码构建（仓库不随附预编译二进制） | — | — | 构建命令见 §3 与 [`development.md`](development.md) |
| 源码归档与 `SHA256SUMS` | `dist/game-link-v0.2.5-source.tar.gz`/`.zip`、`dist/SHA256SUMS` | 见 `dist/SHA256SUMS`/交接说明 | **以 `dist/SHA256SUMS` 与实际文件为准**（三行主资产：exe+两份归档；归档哈希不内嵌本文） | captain 已在最终发布提交上重新生成并冻结 v0.2.5 源码归档/新版 `SHA256SUMS`/`RETEST-HANDOFF-v0.2.5.md`，随主程序 GitHub Release `v0.2.5` 上传；扩展 zip 由已签名清单固定，属独立 Release，不列入主 `SHA256SUMS` |
| 最终验收报告 | [`docs/final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md) | — | — | `t11` 已产出 PASS（本机可执行范围 + 继承 WSL2/QA 证据 + 离线/本地发布物一致性）；captain 已追加发布冻结/GitHub 实跑注记；真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2、外部 Linux/公网、Docker/systemd 实机、Windows 原生 `-race` 仍 NOT RUN |

校验示例（Windows PowerShell；下载后自行核对）：

```powershell
Get-FileHash .\GameLink.exe -Algorithm SHA256
Get-FileHash .\gamelink-ext-virtual-lan-1.0.0.zip -Algorithm SHA256
(Get-Item .\GameLink.exe).Length
(Get-Item .\gamelink-ext-virtual-lan-1.0.0.zip).Length
# 期望 SHA-256 与大小与上表（或最终 Release 附件/随附 SHA256SUMS）一致
```

> 扩展包只通过客户端扩展页从官方 GitHub Releases 在线下载并由客户端校验；仓库不提供离线安装入口，也不支持第三方源/镜像/本地包。若官方 Release 资产尚未发布或网络不可用，扩展页只会显示错误并保留旧状态，不会回退到其他来源。

## 3. 构建、使用与发布命令

### 3.1 从源码构建（Windows 开发机）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File scripts/check.ps1                 # 根模块：gofmt/vet/go test ./.../go build
pwsh -NoProfile -File desktop/scripts/check.ps1         # 桌面：tsc/vitest/vite + Go gofmt/vet/test
pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall   # 重建单 exe（复制到 dist/GameLink.exe）

# 扩展 helper / 扩展包（确定性；候选 zip 不提交）
pwsh -NoProfile -File scripts/go.ps1 test ./extensions/virtual-lan/... -count=1
pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip
pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json
```

- 扩展包构建脚本会先 `go vet`/测试扩展、交叉构建 helper、校验官方 Wintun 0.14.1 归档/DLL/许可证哈希与 Authenticode，再确定性打包并自检；**发布时必须用当次最终 zip 的 `size`/`sha256` 签署清单**。不要手工改 `extensions/manifest.json`，也不要把 zip/私钥提交入库。
- 服务端/客户端 CLI 交叉构建与版本核对见 [`development.md`](development.md) 与 [`deploy-docker.md`](deploy-docker.md) / [`deploy-systemd.md`](deploy-systemd.md)。

### 3.2 使用入口

- **升级服务端**：Docker/systemd 按部署文档第 10.3 节替换到 `0.2.5` 并保留 v2 数据；确认 `gamelink-server version` 输出 `gamelink-server 0.2.5 (protocol v2)`、`healthcheck` 通过、端口与指纹不变。
- **升级桌面与 CLI**：用校验通过的 `GameLink.exe` 替换旧 exe（数据目录 `%APPDATA%\GameLink` 保留）；CLI 替换为 `2.0.5`。首次打开扩展页会自动在线刷新清单一次，也可点「刷新清单」。
- **使用虚拟局域网**：按用户手册 [`extensions-vlan-guide.md`](extensions-vlan-guide.md) 操作（安装扩展 → 启用并同意 UAC → 房主/管理员创建房间 → 加入/分配 IP → 双机验证）。真实 Wintun、UAC、防火墙、双机发现与休眠恢复必须在真实 Windows 环境按人工清单复核。
- **CLI**：`gamelink-client 2.0.5` 的命令表与 v0.2.4 相同，新增的是 `client.Manager` 的 VLAN/扩展 API（供桌面/自动化使用；CLI 未新增 VLAN 子命令）。详见 [`development.md`](development.md) §5.2 与 [`client-v2-api.md`](client-v2-api.md) §20。

### 3.3 扩展签名发布（GitHub Actions）

- 工作流：[`.github/workflows/extension-release.yml`](../.github/workflows/extension-release.yml)，仅 `workflow_dispatch` 手动触发；`dry_run=true` 只构建/测试/签名/验签、不发布不推送。
- Secret：`EXT_VLAN_SIGNING_KEY`（标准 base64 的 32 字节 Ed25519 种子或自洽 64 字节私钥；**只由签名步骤 env 读取，从不打印/入 artifact/入命令行参数**）。
- 流程：`windows-latest` 构建并自测 `gamelink-ext-virtual-lan-<version>.zip` → 上传为 workflow artifact → 独立发布 job（最小 `contents: write`）用 Secret 经 `cmd/gamelink-extsign sign` 更新并重签 `extensions/manifest.json` → 用内嵌生产公钥 `verify -in … -asset <zip>` → 先创建/更新独立 Release `ext-vlan-v<version>` 并上传 zip（及可选 `extensions-manifest.json`）→ 再把已签名清单提交推送到 `main`（`[skip ci]`）。
- 本地等价演练（不创建 Release、不推送、不改官方清单）：`pwsh -NoProfile -File scripts/extension-release-local.ps1 -SkipBuild`（默认只写副本 `manifest.signed.json`）。
- **真实状态：已完成本地验证与真实 GitHub Actions/Release 发布**。仓库 Actions Secret `EXT_VLAN_SIGNING_KEY` 已由 captain 通过 API 写入（未打印/未入库）；workflow `dry_run=true` 运行 `51997185065` 与正式运行 `51997467696` 均 **success**；正式运行在 `windows-latest` 重建/签名/验签并创建独立 Release `ext-vlan-v1.0.0`（assets：`gamelink-ext-virtual-lan-1.0.0.zip` 1,998,714 B / `cdb3cd3d…ff2b3`、`extensions-manifest.json` 819 B），随后由 `github-actions[bot]` 将重签后的 `extensions/manifest.json`（签名 `fb70f2c5…cca03`）提交到 `main`（`9e9f5ab`）。captain 已在线获取 raw `main` 清单（SHA-256 `54cdf96a…bfb8a3`）与 Release 资产，以内嵌生产公钥执行 `gamelink-extsign verify` 返回 `manifest_ok/asset_verified/package_layout_checked=true`。真实 Wintun/SCM/UAC/防火墙/双机等仍见 §4.2 的其他项（NOT RUN）。

### 3.4 文档自检与 QA09/QA10（`t10/docs-v025` 范围）

- `docs-v025` 只更新根文档、新增手册/发布说明/复测任务书与历史注记；未改代码、测试、部署、桌面 README、`client-v2-api.md`、`protocol*.md`、`extensions.md`/`virtual-lan.md` 技术契约。
- 自检（`t10` 定稿时实跑，结果已回填 [`release.md`](release.md) §4.2）：Markdown 自检扫描 39 个文件，链接/锚点、代码围栏、表格列数、敏感模式均 0 问题；`tests` 的 `TestQA09_RepositoryHygieneAndSecretScan` **PASS**（candidates=371，无敏感/禁止产物命中）与 `TestQA10_DeployStaticReview` **PASS**（`version_metadata_v025` 等子测试全过；`docker_runtime_availability` 为 `DOCKER-UNAVAILABLE`）。这些只覆盖仓库卫生/静态一致性与文档自检，不代表真实驱动/在线发布已运行。

## 4. 验证结果与未实跑边界（如实披露）

### 4.1 已实际执行并通过（v0.2.5 工作树；详见 QA 报告 §13）

- **`t11` 最终快照复跑（Windows 本机，日志 `.tools/tmp/t11/`）**：根 `scripts/check.ps1` exit 0；桌面 `desktop/scripts/check.ps1` exit 0（tsc、vitest 8 文件 72 用例、vite）＋无缓存 `go test ./... -count=1` exit 0；全量 `tests -count=2 -shuffle=on` exit 0（167.876s）；QA06 `-count=200` exit 0（57.133s）、QA04 `-count=300` exit 0（115.903s）、QA11/12/13 `-count=10 -shuffle=on` exit 0（34.055s）；extmanifest/extsign `-count=20`、helper/vlan-pack `-count=5`、client VLAN `-count=5`、server VLAN `-count=5` 全 exit 0；Linux 交叉 amd64 build/vet + 14 个含测试包 `test -c`（14 ELF）+ arm64 build exit 0；本地 `scripts/extension-release-local.ps1`（生产私钥只读本机忽略文件、不打印）重建 zip 1,998,714 B/`cdb3…ff2b3` 并与内嵌生产公钥验签/包校验一致；exe 双份 16,531,968 B/`e957…f36da3`/PE `0.2.5`/`0.2.5.0`；QA09/QA10 与文档自检在最终文档后复跑通过（详见 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md) §4）。
- **静态/构建**：`pkg/extmanifest` 与 `cmd/gamelink-extsign` 测试（含 `-count=20`）；扩展 helper/`vlan-pack`（含 `-count=5`，Windows 真实命名管道往返/超时/取消）；`client -run VLAN -count=5`、`server -run VLAN -count=5`；Linux amd64 `build`/`vet`/15 包 `test -c` 与 arm64 `build` 交叉通过。
- **质量门**：根 `scripts/check.ps1` exit 0；`desktop/scripts/check.ps1` exit 0（`tsc --noEmit`、vitest 8 文件 72 用例、vite 生产构建）；桌面无缓存 Go `go test ./... -count=1 -v` 28 顶层 PASS / 0 FAIL（含扩展管理/回滚/卸载失败保留/帮助重连与退出清理/真实 server 集成回归）。
- **独立 QA**：新增 `tests/qa_v025_extension_test.go`（QA11 3 顶层）、`tests/qa_v025_vlan_test.go`（QA12 3 顶层）、`tests/qa_v025_helper_test.go`（QA13 1 顶层）；`-run '^TestQA1[123]_' -count=10 -shuffle=on` Windows 70 PASS / 0 FAIL。
- **回归与稳定性**：集成树 QA06 `-count=200` 200 PASS / 0 FAIL；QA04 `-count=300`/`-count=500` PASS；Windows 全量 `tests -count=2 -shuffle=on` 两轮各 102 顶层 PASS / 0 FAIL / 0 SKIP；无 `.git` Windows 副本 50 PASS / 0 FAIL / 1 设计 SKIP。
- **WSL2 Linux（真实 `-race`，本机虚拟化 Linux）**：全量 `tests -count=2 -shuffle=on` 100 PASS / 0 FAIL / 2 设计 SKIP；全量 `-race ./tests -count=1` 50 PASS / 1 设计 SKIP / 0 DATA RACE；QA11/12/13 `-race -count=3` 21 PASS；extmanifest/extsign、扩展、client/server VLAN、QA06/QA04 定向 `-race` 全 PASS；全部 WSL 日志 0 DATA RACE / 0 panic。
- **产物/清单**：exe 两处字节一致（SHA-256 `e957…36da3`、16,531,968 B、PE `0.2.5`/`0.2.5.0`）；扩展候选 zip 大小/SHA-256 与签名清单一致、`TestOfficialManifestFile` 通过、恶意 zip/篡改清单/错误密钥全部拒绝；QA 报告 [`QA-REPORT-v0.2.4.md`](../tests/QA-REPORT-v0.2.4.md) 归档与修改前报告逐字节一致。

### 4.2 NOT RUN（未实跑，不得写成已通过）

1. **真实 GitHub Actions / Release / 在线下载**：**已由 captain 发布阶段实跑并核验通过**（原先 t11 交付时 NOT RUN）。Secret `EXT_VLAN_SIGNING_KEY` 仅作签名步骤 env 注入，运行 `51997185065`（dry-run）与 `51997467696`（正式）均 success；独立 Release `ext-vlan-v1.0.0` 已创建（target `d4a25a0`，Release ID `498781316`），`gamelink-ext-virtual-lan-1.0.0.zip`（1,998,714 B / `cdb3cd3d…ff2b3`）与 `extensions-manifest.json`（819 B）已上传；签名清单已由 bot 提交到 `main`（`9e9f5ab`）；真实 `raw.githubusercontent.com` 拉取 SHA-256 `54cdf96a…bfb8a3` 与 Release 资产下载 1,998,714 B / `cdb3…ff2b3` 均经生产公钥 `verify -in … -asset …` 通过。GitHub 分支保护/环境审批/外部泄露扫描等治理审计未另行执行（NOT RUN）。
2. **真实 Windows 内核/系统**：Wintun 0.14.1 驱动签名/加载、`GameLink VLAN` 适配器创建与静态 IPv4/MTU/跃点实际生效、IPv6 绑定禁用、`GameLinkVlanHelper` 作为 `LocalSystem` 服务的真实 SCM 安装/启动/停止/升级/卸载、UAC 弹窗/拒绝/取消、防火墙 `New-NetFirewallRule` 与网络位置 Private 实际生效/清理、服务上下文中的管道 ACL 跨用户隔离、休眠/唤醒与网络变化恢复、桌面崩溃自动清理/重连真实场景——**全部 NOT RUN**；仅以 provider 测试（fake/命令生成/Windows 测试进程内真实命名管道）与人工清单覆盖。
3. **真实双机**：两台 Windows 经中继的 IPv4 单播/子网广播/受限广播/mDNS(5353)/SSDP(1900)/实际游戏局域网发现、真实网络隔离与慢目标——**NOT RUN**（本机仅真实 server+client 进程内多实例覆盖协议/数据面）。
4. **真实桌面 exe / WebView2 / 人工 UI**：未启动 `dist/GameLink.exe`，未做真实窗口目视、扩展页滚动/UAC 对话框/SmartScreen/托盘人工交互；exe 未签名；前端 jsdom+Mock 72 用例不等同真实 UI 与真实 helper 联调。
5. **外部独立 Linux / 云主机 / 公网 / WAN / NAT**：WSL2 是同一开发机上的虚拟化 Linux（真实内核与 race detector），不能替代外部独立主机多轮完整 `-race`、长稳与公网复测；**Windows 原生 `-race` 未执行**（工具链默认 `CGO_ENABLED=0`）。
6. **Docker / systemd 实机**：本机无 `docker` CLI（QA10 记 `DOCKER-UNAVAILABLE`），未构建/运行 0.2.5 镜像、未验证容器健康检查、systemd 0.2.5 单元实机运行或 v0.2.4→v0.2.5 保数据升级；Linux 交叉编译只证明可构建。
7. **外部生产私钥治理审计（部分 NOT RUN）**：Actions Secret `EXT_VLAN_SIGNING_KEY` 已配置并在真实 workflow 中成功使用，私钥未打印/未入库/未写入产物；仓库分支保护/环境审批/外部泄露扫描/runner 日志脱敏的外部审计未另行执行（NOT RUN）。
8. **最终发布冻结（captain）**：**已完成**——captain 已创建 annotated `v0.2.5` 标签，重新生成并冻结 v0.2.5 源码归档/新版 `dist/SHA256SUMS`/`dist/RETEST-HANDOFF-v0.2.5.md`，推送 `main` 与标签，并创建主程序 GitHub Release `v0.2.5` 上传 exe、两份源码归档、`SHA256SUMS` 与交接说明；外部 Linux 复测与 Windows 人工 M1–M8 仍待交回。

## 5. 发布后人工复核与外部复测

- **Linux 服务端聚焦复测**：按 [`server-retest-v0.2.5.md`](server-retest-v0.2.5.md) 执行：A1 版本/构建/包单测与 QA11 离线校验（不依赖 GitHub）；A2 全量回归与随机顺序；A3 多轮完整 `-race` + VLAN/扩展定向 `-race`；A4 0.2.5 功能/兼容冒烟（旧协议/旧服务端仿制、旧端口映射）；A5 聚焦压力（QA04 `-count=200/300/500`、QA06 `-count=200`、VLAN/扩展多轮）；B Docker 8443/udp 0.2.5 实机冒烟；C systemd 443/udp 0.2.5 实机冒烟；D 公网/WAN；W Windows 真实 Wintun/UAC/防火墙/双机发现/休眠人工清单。报告交回前不预填任何外部结果。
- **Windows 人工验证清单**：先按 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md) M1–M8 记录真实环境证据（包与验签安装、命名管道 ACL/握手、Wintun/适配器/无出口、防火墙/网络位置/规则清理、双机单播/广播/组播 mDNS/SSDP、休眠/唤醒、崩溃/断开清理与重连、更新/回滚/卸载）；只读收集脚本 `extensions/virtual-lan/scripts/manual-verify.ps1` 可辅助收集服务/适配器/IP/路由/网络位置/防火墙证据（不安装/不启停服务、不改策略）。
- **桌面人工复核**：按 [`desktop/README.md`](../desktop/README.md) 与 [`extensions-vlan-guide.md`](extensions-vlan-guide.md) 在真实 Windows 桌面会话启动已校验 exe，复核扩展页加载/刷新/安装/启用 UAC/停用/更新/卸载确认/日志原文与原有页面回归、托盘与关闭行为。

## 6. 已知限制（摘要；完整见安全文档、FAQ 与用户手册）

1. **Game Link 核心仍不是 VPN/端到端加密**：中继服务端在内存中转发明文（含 VLAN IPv4 覆盖层流量），可见流量元数据；只用于信任的自建/可信服务端。虚拟局域网只是可选的**房间内 IPv4 私网 L3 覆盖层**，不是公网/全屋组网工具。
2. **虚拟局域网仅 IPv4、仅 Windows 桌面扩展、仅同房间在线持租约者**：无 IPv6、无 ARP/L2 桥接、无 DHCP、无 DNS、无默认网关/出口路由、无 NAT、无 ICMP 代答、不访问互联网；仅允许 RFC1918 `/16../29` 房间子网；单播仅到同房间该 IP 的在线租约持有者；子网广播/受限广播/组播仅扇出给同房间其他在线持租约者（不回发送者）；跨房间/跨网络严格隔离。游戏/应用的局域网发现（mDNS/SSDP/广播）效果取决于对端应用与真实 Windows 防火墙/网络位置是否生效（真实环境尚待人工验证）。
3. **全局单房间**：同一参与者（含房主）同一时刻只能加入一个房间（跨全部网络）；切换须先离开再加入。访客只读房间列表，不能加入或持有租约；被降级为访客会立即失去租约。
4. **租约无过期、离线保留**：成员断线/重启保留租约与 IP，直到主动离开、被踢、降级访客、房间更新使其不合法、房间被删除或网络被删除；离线租约占用地址/容量（每房间 ≤64），管理员可通过编辑/删除房间或踢出回收。
5. **QUIC DATAGRAM 不可靠**：VLAN 覆盖层分片（默认 MTU 1400、单 IPv4 包 ≤1500、单数据报 ≤1200、最多 4 片）丢一片即整包丢弃、不重传、不保证顺序；高丢包/大包/发现流量可能丢失；TCP 上层会自行重试。服务端默认每连接 1000 包/s、4 MiB/s，每房间 5000 包/s、32 MiB/s 入向限速，超限静默丢弃。
6. **官方扩展仅 `virtual-lan 1.0.0`（Windows）**：不支持离线安装包、第三方源、镜像、自定义清单 URL、后台自动更新或降级；清单在线刷新/下载/安装依赖 GitHub 可用性与官方 Release 实际发布状态。数字签名只能证明清单/包来自持有官方 Ed25519 私钥的发布者且未被篡改；**不能替代代码审计或沙箱**；`wintun.dll` 为官方 Wintun 0.14.1（Authenticode `WireGuard LLC`），扩展包/helper/exe 本身未做 Authenticode 代码签名。
7. **UAC 与权限**：首次启用/更新服务/卸载需要管理员同意 UAC；用户取消视为失败并保留原状态。停用不发 UAC、保留 `GameLinkVlanHelper` 服务与用户扩展文件。卸载为明确不可逆确认，部分失败会如实报告未完成项并保留文件供重试。服务以 `LocalSystem` 自动启动；停用/断开后保持服务但清理适配器 IPv4/规则/转发，等待下次连接。
8. **既有已知产品边界 LN-R023-02（v0.2.4 记录，运行时未改、非 v0.2.5 阻断）**：Linux 上若 `external_port` 落在 OS 临时端口范围，所有者重连新建的 QUIC 客户端 wildcard socket 可能抢占刚释放的端口，使请求者回环监听 `bind: address already in use`；`external_port` 请避开临时范围（推荐 `8443`/`443` 或 `20000–29999`），排障见 [`faq.md`](faq.md) G4。
9. **验证边界**：真实 Wintun/SCM/UAC/防火墙生效/双机广播 mDNS SSDP/休眠恢复、真实 exe/WebView2 人工交互、外部独立 Linux/云主机/公网、Windows 原生 `-race`、Docker/systemd 实机与 v0.2.4→v0.2.5 升级仍为 **NOT RUN**；GitHub Actions/Release/在线下载已由 captain 实测验证（§3.3 与本文状态），自动化 fake/命令生成/进程内多实例/真实命名管道测试不替代真实 Windows 环境验证。

## 7. 相关文档与索引

- 用户：[README](../README.md)   [扩展与虚拟局域网用户手册](extensions-vlan-guide.md)   [常见问题](faq.md)   [安全说明](security.md)
- 部署：[Docker 部署](deploy-docker.md)   [systemd 部署](deploy-systemd.md)
- 契约与实现：[protocol.md](protocol.md)   [protocol-v2-notes.md](protocol-v2-notes.md)   [virtual-lan.md](virtual-lan.md)   [extensions.md](extensions.md)   [client-v2-api.md](client-v2-api.md)（§20）   [desktop/README.md](../desktop/README.md)   [extensions/README.md](../extensions/README.md)   [extensions/virtual-lan/README.md](../extensions/virtual-lan/README.md)   [扩展人工验证清单](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)
- 开发与发布：[development.md](development.md) · [architecture.md](architecture.md) · [release.md](release.md)（v0.2.5 发布候选清单与回填） · [server-retest-v0.2.5.md](server-retest-v0.2.5.md) · [final-acceptance-v0.2.5.md](final-acceptance-v0.2.5.md)（最终集成验收报告，已产出）   [QA 报告 §13](../tests/QA-REPORT.md)
- 历史归档（顶部已加注，不适用于 v0.2.5）：[release-v0.2.4.md](release-v0.2.4.md) · [final-acceptance-v0.2.4.md](final-acceptance-v0.2.4.md) · [server-retest-v0.2.4.md](server-retest-v0.2.4.md) · [release-v0.2.3.md](release-v0.2.3.md) · [release-v0.2.2.md](release-v0.2.2.md) · [release-v0.2.1.md](release-v0.2.1.md) · [release-v0.2.0.md](release-v0.2.0.md) · [QA-REPORT-v0.2.4.md](../tests/QA-REPORT-v0.2.4.md)
