# Game Link（鸽链）t9 最终集成验收报告

> **历史文档（v0.1.0 最终验收；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文件是 v0.1.0 发布时的 t9 最终集成验收报告，仅作历史记录保留；其中的版本号、exe 大小/SHA-256、测试计数与部署默认端口（Docker 443/udp + `cap_add`）均为 v0.1.0 当时的事实，**不适用于 v0.1.1，更不适用于 v0.2.4**。v0.1.1 的最终集成验收报告见 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)（历史）；v0.2.0/v0.2.1/v0.2.2 的验收报告作为历史归档（[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)、[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)）；v0.2.3 已冻结并完成外部 Linux 复测，其验收报告见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)（历史），任务书见 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 v0.1.1 的 Linux 实机复测任务书作为历史保留于 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)。

> 任务：`t9 [final-integration]`（Timeline `tree-450b6df078e8bf34`）　执行：`architect`（基础架构师 / Go 工程师）　日期：2026-12-23
>
> 范围：核对全部成员交付与最终工作区，独立复跑根质量门、测试、构建、Windows 单 exe 重建与真实二进制冒烟；检查协议一致性、安全边界、部署模板、文档与敏感信息；修复残留集成问题并给出交付结论与验证边界。
>
> 说明：本文件只使用仓库相对路径、回环/示例地址与占位符；不包含真实服务器、密钥、邀请码、日志或本机路径。

## 1. 结论

**结论：PASS（通过，可交付）**，同时明确披露未实跑边界（见第 7 节）。

- 根模块 `gofmt`、`go vet ./...`、`go test ./...`、`go build ./...` 全部通过（`scripts/check.ps1` exit 0）。
- 28 个端到端/安全 QA 顶层测试函数（`tests/`）在 `-count=2 -shuffle=on` 下两轮全部通过；`client` 45、`cmd/gamelink-client` 5、`cmd/gamelink-server` 3、`desktop` 5 个顶层测试通过。
- 桌面端质量门通过：前端 6 个测试文件 50 项通过 + 类型检查 + 生产构建；桌面 Go `gofmt`/`vet`/`test` 通过。
- Windows 单 exe 已从**提交后的干净源码树**重建，连续两次哈希一致；版本资源、内嵌前端文件与无本机路径标记均已核对。
- 真实二进制黑盒冒烟通过：`gamelink-server init/run/healthcheck`、房主建房、TCP+UDP 经回环映射 `127.77.0.1` 真实回显、成员在线列表、踢人后设备立即失效且监听关闭。
- 共享基础（`pkg/*`、`scripts/*`、`go.mod`/`go.sum`、`docs/protocol.md`）自 foundation 提交 `1eaeb8a` 后**零改动**；服务端/客户端实现与协议契约一致，未发现阻断性集成缺陷。
- 独立 QA 报告（`tests/QA-REPORT.md`）结论 PASS；t11 修复的 F1/F2 与成员运行态竞态已在最终代码上回归通过，本轮未发现新缺陷。
- 本轮由 architect 直接处理的残留集成问题均为**非行为性**：5 处桌面源码过期注释、文档校验值/状态同步、QA 报告一处本机目录名脱敏与 t9 备注、新增本报告（见第 6 节）；未改动任何 Go 运行时逻辑、前端运行逻辑、协议或部署模板。

## 2. 提交与交付物

### 2.1 提交

| 提交 | 内容 |
|---|---|
| `1eaeb8a` | foundation：共享协议/邀请码/配置/传输包、工具链脚本、server/client stub、`docs/protocol.md`（architect，t1） |
| `4f7a922` | **交付源码树提交（RC1）**：服务端、客户端核心与 CLI、Windows 桌面端、QA 测试与报告、部署模板、全部文档、LICENSE、SECURITY、CI（架构师在 t9 汇总各成员交付后统一提交；202 个文件） |
| 紧随 `4f7a922` 的 docs 同步提交（RC2） | 记录最终 exe 校验值、t9 复验结果、QA 报告 §11 备注与本报告；仅文档/测试报告变更。完整哈希见 `git log` |

- `desktop/` 是独立 Go module，通过 `replace github.com/game-link/game-link => ../` 使用根模块 `client` 包；根模块 `go test ./...` 不覆盖它，需单独运行桌面质量门（本报告已执行）。
- 提交作者为中性身份 `Game Link Dev <dev@gamelink.invalid>`；未使用任何真实个人信息。
- 发布收尾：按团队分工由 captain 在最终发布提交上创建 `v0.1.0` 标签，并在本地 `dist/` 生成 `GameLink.exe`、源码归档与校验文件；仓库未配置远端，未执行推送或 GitHub Release 上传。

### 2.2 最终 Windows 客户端产物（发布资产，不在 git 内）

| 项 | 值 |
|---|---|
| 路径 | 仓库根 `dist/GameLink.exe`；Wails 原始输出 `desktop/build/bin/GameLink.exe`（两者字节一致） |
| 大小 | **15,242,752 字节**（约 14.54 MiB） |
| SHA-256 | **`e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`** |
| 构建 | 在提交 `4f7a922` 的干净工作区执行 `pwsh -NoProfile -File desktop/scripts/build.ps1` 两次，两次均得到同一大小与 SHA-256；构建后 `git status` 保持干净 |
| 内容 | PE x86-64 GUI 子系统；Go 1.27.5、`-trimpath=true`、`CGO_ENABLED=0`、tag `desktop,wv2runtime.download,production`；内嵌 `desktop/frontend/dist` 全部 16 个文件；版本资源 `ProductName=Game Link（鸽链）`、`ProductVersion`/`FileVersion=0.1.0`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`；可提取到品牌图标；未签名 |
| 本机标记扫描 | ASCII 与 UTF-16LE 扫描 `C:` 用户目录标记、工作区/项目目录名、用户名等均 **0 命中**；`glhost_` 仅作为应用常量前缀出现，无密钥；无 DPAPI 密文样本 |
| 运行要求 | Windows 10 2004+ / Windows 11 x64，WebView2 Runtime，普通用户权限；未做 Authenticode 签名 |

**哈希变化说明（重要）**：

| 构建 | 大小 | SHA-256 | 说明 |
|---|---|---|---|
| t5 交付产物 | 15,238,656 | `3ad51344…16e30` | QA-REPORT §10.1 在 t12 时核对的是这个旧产物 |
| t9 未提交（脏）工作区重建 | 15,242,752 | `78701030…59a7` | 仅用于诊断；前端资源文件名与内容未变，差异来自构建状态/源码注释 |
| **t9 提交 `4f7a922` 干净工作区重建（两次一致）** | **15,242,752** | **`e7cef248…f90`** | **最终发布校验值**；`README.md`、`docs/development.md`、`docs/release.md`、`desktop/README.md` 已同步 |

Wails/Go 桌面构建并非跨环境逐字节可复现（`docs/release.md` §2.2 已注明）；同一提交、同一环境连续重建一致。QA-REPORT §10.1 的旧哈希保留为历史核对记录，§11 已追加说明；测试结论来自同一源码状态，不受影响。

### 2.3 本轮从当前源码 `-trimpath` 构建的 CLI / 服务端（临时核对产物，非发布资产，核对后已清理）

| 产物 | 大小（字节） | SHA-256 | 版本输出 |
|---|---|---|---|
| `gamelink-server.exe`（windows/amd64） | 8,270,848 | `6eafab8dada08e0273179e73d0e898d7bf2f076a30535db31d47b9126ce10b5f` | `gamelink-server 0.1.0 (protocol v1)` |
| `gamelink-server-linux-amd64`（CGO 关闭） | 8,044,704 | `7475faa8f5905fab9d9dad800204af747d21f596b612990bfb455d2ec711816b` | 交叉构建成功，未在 Linux 执行 |
| `gamelink-client.exe`（windows/amd64） | 7,998,464 | `b788d217feab4cbeb2ffc24db043020677598095fa3c07c119067a15e860e9bd` | `gamelink-client 1.0.0 (协议版本 1)` |

构建命令：`pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.1.0" -o <out> ./cmd/gamelink-server`（客户端去掉 `-X main.version`）；Linux 目标另设 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`。仓库不随附预编译 CLI，Release 附件只需上传 exe 与校验文件。

## 3. 复验命令与实测结果

所有命令均在最终工作区（提交 `4f7a922` 的状态；文档/注释清理后复跑相应项）实际执行：

| # | 命令 | 结果 |
|---|---|---|
| 1 | `pwsh -NoProfile -File scripts/check.ps1`（根质量门） | **exit 0**，29.8 s：`[ok] gofmt`、`[ok] go vet`；`client` ok 25.571 s、`cmd/gamelink-client` ok 0.387 s、`cmd/gamelink-server` ok 0.610 s、`pkg/{config,invite,protocol,transport,zbase32}` 全部 ok、`server` ok 16.562 s、`tests` ok 21.303 s；`[ok] go test`、`[ok] go build` |
| 2 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **exit 0**，43.4 s（包内 42.260 s）：28 个顶层测试函数两轮随机顺序全部通过 |
| 3 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v` | **exit 0**：`TestQA10_DeployManifestsStaticReview` 全部子项 PASS；`TestQA09_RepositoryHygieneAndSecretScan` 通过（加入本报告后：`candidates=203 textScanned=193 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`，均为回环/未指定/RFC1918/RFC5737/示例占位地址）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS |
| 4 | `pwsh -NoProfile -File desktop/scripts/check.ps1`（注释清理后复跑） | **exit 0**，11.4 s：前端 `tsc --noEmit`、vitest 6 文件 50 项通过、`vite build` 成功；桌面 Go `gofmt` 无差异、`go vet`、`go test` 通过 |
| 5 | 桌面 Go `go test ./... -count=1`（独立调用） | **exit 0**，`ok github.com/game-link/game-link/desktop 0.445s` |
| 6 | 顶层测试计数（`go test -list '^Test'`） | `tests`=28、`client`=45、`cmd/gamelink-client`=5、`cmd/gamelink-server`=3、`desktop`=5，与文档/QA-REPORT 一致 |
| 7 | Windows 服务端/客户端 CLI 构建（`-trimpath -s -w`） | **exit 0**；大小/哈希/版本见 §2.3 |
| 8 | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 构建服务端 + `GOOS=linux go vet ./...` | **exit 0**（Linux 专属属主测试仅编译，未在 Linux 执行） |
| 9 | `pwsh -NoProfile -File desktop/scripts/build.ps1` ×2（干净提交 `4f7a922`） | **exit 0** ×2，12.8 s / 12.5 s；两次 `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 均 15,242,752 字节、`e7cef248…f90`；`git status` 干净 |
| 10 | 最终 exe 元数据/内嵌资源/标记扫描 | 见 §2.2：16/16 前端文件命中、版本资源一致、图标可提取、本机标记 0 命中 |
| 11 | 独立敏感信息扫描（自写脚本，对 `git ls-files -co --exclude-standard`） | 无 `.exe/.dll/.pem/.key/…` 或运行期 JSON 被跟踪；文本中的本机路径/用户名类模式仅出现在 QA 报告的扫描模式说明与扫描器自检常量中（非实际路径）；类密钥命中仅合成测试向量与扫描器自检；二进制（6 张预览图 + 2 个图标资源）0 命中；无新增公网地址（全部为回环/私网示例/文档占位/版本号） |
| 12 | 真实二进制黑盒冒烟（§4） | **通过** |

> 说明：`go test -race` 在本机不可用（无 C 工具链），未执行；CI 已配置 Linux `-race` 作业但未在 GitHub 实跑。

## 4. 真实二进制黑盒冒烟（独立于 Go 测试框架）

用 §2.3 构建的服务端/客户端可执行文件与一个临时 Node 回显程序（TCP 39001、UDP 39002，仅 `127.0.0.1`），在 `.tools/tmp/` 下的隔离目录完成（临时建房密钥、邀请码、数据目录在测试后全部删除，未写入仓库文件）：

1. `gamelink-server init --listen 127.0.0.1:18443 --state data/state.json` → exit 0，生成 `server.json`、`certs/server.crt.pem`、`certs/server.key.pem`，stdout 打印建房密钥（仅一次）、证书指纹与 `host_key_id`；配置文件不含建房密钥明文。
2. 启动 `gamelink-server run --config server.json`，`gamelink-server healthcheck --config server.json` → `ok 127.0.0.1:18443`（exit 0；以配置证书指纹固定 TLS，执行 HELLO+PING）。
3. 房主 CLI：`host add --server 127.0.0.1:18443 --host-key <建房密钥> --fingerprint <init 输出指纹>` → exit 0（`confirmed=true`、`fingerprint_pinned=true`、`host_key_hint` 为掩码）；`host create` → 生成 `host` 网络（随机 `network_id`、回环地址 `127.77.0.1`）；`service add` 两次分别登记 EchoTCP（本地 39001→对外 39001）与 EchoUDP（本地 39002→对外 39002）；`invite new --ttl 1d` → 生成规范 `GLI1-…` 邀请码（216 字符，仅保存在临时目录变量中，未入文档/仓库）；`members list` → `[]`。
4. 启动房主 `run --network <id>` 与本地回显目标；成员侧独立数据目录执行 `member import --device-name "T9 Member" --code <邀请码>` → exit 0，分配 `member_id` 并保存档案；启动成员 `run`。
5. 经成员回环地址 `127.77.0.1:39001/39002` 校验：**TCP 回显 23 字节一致；UDP 回显 28 字节（`ECHO:` 前缀 + 载荷）一致**；`members list` 显示该成员 `online=true`。
6. `member kick` → 返回“已将该设备移出网络并吊销其设备身份……如需彻底阻断旧邀请码，请立即更换邀请码”的提示；`members list` → `[]`；成员 `status` → `state=error, error_code=KICKED, removed=true`，监听服务数 0；再次拨号 `127.77.0.1:39001` → `ECONNREFUSED`（监听已释放）。
7. 冒烟期间观察：在房主 `run` 运行时用第二 CLI 进程执行管理命令会触发协议规定的房主会话接管（新会话顶替旧会话、旧会话自动重连），与 `docs/development.md` §5.2 的警示一致，不是缺陷；冒烟结束后已停止全部临时进程（成员/房主/回显/服务端），并删除临时目录。

## 5. 关键代码、协议一致性与安全边界核对

### 5.1 协议一致性

- `git diff 1eaeb8a 4f7a922 -- pkg scripts go.mod go.sum docs/protocol.md` 为**空**：共享协议、邀请码编解码、配置模型、传输辅助与工具链脚本自 foundation 起未改动；服务端/客户端/桌面/QA 均按该契约实现。
- 帧格式（8 字节头、认证前 4096/认证后通告上限/前导 1024）、消息类型与响应信封、`STREAM_HELLO` 三字段、40 字节 UDP 数据报头与逐跳 `flow_id→route_id→flow_id` 改写、`DEVICE_REVOKED`/邀请码轮换清墓碑、revision 单调与成员快照不含 `invite`、`ConnErr*`/`RelayErr*` 错误码均由 pkg 测试、server/client 测试及 QA 原始协议测试覆盖并通过。
- 签名为常量时间校验字段（指纹固定 `subtle.ConstantTimeCompare`；邀请码哈希 `InviteKeyHash.Equal`），nonce 每连接随机，签名输入域分离（host-auth / member-resume）与源码一致。

### 5.2 服务端（`server/`、`cmd/gamelink-server/`）

- **单 UDP 端口**：非测试代码中网络调用仅有 `net.ResolveUDPAddr` + `net.ListenUDP`（`server/server.go`），无任何出站拨号、外部命令或 HTTP 调用；整个中继仅围绕一个 QUIC Listener/Transport。
- **认证与密钥**：`init` 生成 `glhost_` 建房密钥并只经返回值/stdout 输出一次，配置只含派生 `host_public_key` 与证书路径；`HOST_AUTH` 校验 nonce 签名，失败计数/限流并 `ConnErrAuthFailed`；`MEMBER_JOIN` 哈希常量时间比较、过期判断、墓碑拒绝、成员上限；`MEMBER_RESUME` 设备公钥验签、接管旧成员连接；未认证连接 `AuthTimeout` 关闭。
- **房间/服务/邀请码/踢人**：`ROOM_OPEN` 创建/幂等/接管、房间上限；`SERVICE_SET`/`DELETE` 校验名称/协议/端口、端口冲突、服务上限、幂等 upsert、变更时回收旧映射流/路由；`INVITE_SET` 只收 `key_hash+expires_at`、拒绝已过期/负值、哈希变化清墓碑、哈希相同仅改 TTL 不清墓碑；`MEMBER_KICK` 删除活跃记录并写入墓碑、踢出连接 `ConnErrKicked`、其他成员与房主广播；`ROOM_CLOSE` 回收资源并通知成员；`cleanupConn` 处理离线/接管/停机；状态只在变更时 `revision++`，成员快照绝不带 `invite`。
- **中继**：TCP 流仅接受已认证成员，校验 `network_id/service_id/protocol=tcp`、房主在线、并发与速率，向房主连接新开流写前导并双向泵送（EOF 半关闭传播、流错误码传播、房间字节令牌桶背压、终止时重置）；UDP 逐数据报校验房间/服务/头/分片计数/长度，分配房主连接内唯一非零 `route_id` 并改写，房主回程校验 route 归属与 `service_id/network_id` 一致后改回成员 `flow_id`；所有非法/超限/限速/房主离线静默丢弃；到期清扫。
- **资源与限速**：连接全局/单 IP 上限、握手接受速率、认证失败与加入尝试滑动窗口、控制请求令牌桶（`RATE_LIMITED` + `retry_after_ms`，连续 16 次断开 `ConnErrRateLimited`）、中继开流速率、UDP 单连接/房间速率与房间字节桶、畸形请求 3 次断开、帧/前导/数据报长度上限；`server/limits.go` 与 QA08 实测一致。
- **持久化与日志**：`state_file` 仅含房间/服务/邀请哈希/成员公钥/墓碑与时间戳，原子写 0600、损坏时启动失败而非静默丢弃墓碑；Unix 覆盖写先 `fchown` 临时文件→`Chmod`→`Sync`→`Rename`，无法保留属主时清理临时文件并中止（fail-closed），平台无关决策测试在 Windows 实跑通过；日志调用仅含连接序号、截断网络/成员/服务 ID、host_key_id、错误码与计数器，无密钥/签名/负载/数据报。

### 5.3 客户端核心（`client/`、`cmd/gamelink-client/`）

- **指纹固定**：`dialControl` 对零指纹直接拒绝；常规拨号用 `transport.ClientTLSConfig(pinned)`（仅信任固定 SHA-256，失败返回 `FINGERPRINT_MISMATCH` 类错误）；`ProbeHostFingerprint` 仅握手取指纹、不开流不发帧；`ConfirmHostFingerprint` 要求 `observed == pending` 且不覆盖已固定的不同指纹；初始房主会话同样必须已固定指纹后才允许拨号。
- **回环限制**：成员会话仅以档案校验通过的 `127.77.0.0/16` 内独占地址 + 快照合法服务端口在 `tcp4/udp4` 上监听；`desiredListenerServices` 忽略非法服务并去重；配置被篡改为 `0.0.0.0`/非映射地址时 `NewManager` 拒绝加载（QA04 实测）。
- **房主目标白名单**：`lookupHostTCPService`/`lookupHostUDPServicePort` 只返回本机登记且该网络在线的服务；TCP 拨号地址由代码拼为 `127.0.0.1` + 本地 `LocalPort`，UDP 同样 `DialUDP("udp4", nil, 127.0.0.1:localPort)`；`STREAM_HELLO`/数据报头无地址/端口字段，恶意中继注入额外字段无效（QA04 替身实测金丝雀 0 命中）。
- **密钥与配置**：`config.json` 仅非敏感档案（0600）；`secrets.dat` 在 Windows 经 `CryptProtectData`（当前用户 + 应用 entropy + 不弹 UI）加密，文件为应用魔数前缀 + DPAPI blob；未在日志/错误/配置中出现明文密钥；`ResetDemoData` 之外无演示数据路径（真实模式返回错误）。
- **F1/F2 与运行态修复**：`resetRuntimeForConnect` 在重连前清旧终态；`Options.InviteInvalidGrace`（默认 15s，负值禁用）只作用于已有成员身份自动恢复回退 JOIN 遇 `INVITE_INVALID` 的有界重试，耗尽后终态；`member.go` 先写认证快照运行态基线再回放暂存事件，避免 `host_online` 过期；均已有常规回归并在本轮 `go test ./...` 中通过。
- **CLI**：帮助/旗标/退出码与 `docs/development.md` §5.2 核对一致；全局 `--data-dir`/`--json` 位置与示例正确（本轮黑盒冒烟实际使用）。

### 5.4 桌面端（`desktop/`）

- `main.go` 仅内嵌 `frontend/dist` 并启动 Wails；`app.go` 导出方法一一透传到 `Backend`；唯一生产后端为 `LiveBackend`（`live_backend.go`），通过 `client.NewManager` 工作，不包含 Go Mock 后端文件；`ResetDemoData` 在真实模式返回错误；日志仅内存（≤500 条）；敏感字段只交给 `client.Manager`，界面仅显示 `glhost_••••<末4位>` 掩码。
- 前端仅通过 `DesktopBridge` 访问后端；浏览器预览的 TS Mock 适配器只在无 `window.go.main.App` 时启用，不参与 exe 路径；`desktop/scripts/build.ps1` 使用 `.tools` 隔离工具链、`npm ci`、`tsc --noEmit && vite build`、`wails build -clean -platform windows/amd64 -o GameLink.exe -s -skipbindings -trimpath -v 1` 并复制到 `dist/`。
- 真实 WebView2 窗口的启动/点击/截图仍未自动化验证（见第 7 节）；自动化证据为 `desktop/live_backend_test.go` 的 App 绑定级真实 server+client 集成测试（5 项通过）与 exe 构建/版本资源/内嵌资源/哈希核对。

### 5.5 部署模板、CI 与仓库卫生

- `deploy/Dockerfile`：两阶段（`golang:1.27.5-alpine` → `gcr.io/distroless/static-debian12:nonroot`），仅复制服务端构建所需 5 处路径，`CGO_ENABLED=0`、`-trimpath`、`-s -w -X main.version`；最终 `USER 65532:65532`、`WORKDIR /var/lib/gamelink`、`VOLUME`、exec 形式 `ENTRYPOINT/CMD/HEALTHCHECK`；无 root/shell/危险指令。
- `deploy/docker-compose.yml`：`network_mode: host`、`read_only: true`、`user 65532:65532`、`cap_drop: ALL` + `cap_add: [NET_BIND_SERVICE]`、`no-new-privileges`、`tmpfs /tmp`、`./data:/var/lib/gamelink`、`command: ["run"]`、健康检查与重启策略；注释覆盖高位端口替代方案与卷属主处理。
- `deploy/gamelink-server.service`：`Type=exec`、`User/Group=gamelink`、`ExecStart=/usr/local/bin/gamelink-server run --config /etc/gamelink/server.json`、`AmbientCapabilities/CapabilityBoundingSet=CAP_NET_BIND_SERVICE`、`NoNewPrivileges`、`UMask=0077`、`StateDirectory=gamelink`、`ReadWritePaths=/var/lib/gamelink`、`ProtectSystem=strict`、`ProtectHome`、`PrivateTmp/PrivateDevices/ProtectKernel*/ProtectControlGroups/Restrict*` 等加固项；与部署文档一致。
- `deploy/server.example.json` 为明显占位（占位 `host_public_key` 被 `config.LoadServer` 拒绝，不会误当可运行配置）；`deploy/data/.gitignore` 忽略卷内一切生成物。
- `.github/workflows/ci.yml`：`go`（Linux gofmt/vet/test + `-trimpath` 构建 server/CLI 并运行 version）、`race`（Linux `go test -race -count=1 ./...`）、`desktop`（Windows Node 22 + Wails v2.17.4、前端 test/build、桌面 gofmt/vet/test、`wails build ... -trimpath`、上传未签名 CI 产物 7 天）、`docker`（仅构建镜像并运行 version，不推送）；顶层 `permissions: contents: read`、并发取消。本地仅静态/YAML 解析，未在 GitHub 实跑。
- 仓库卫生：`.gitignore`/`desktop/.gitignore` 使 `.tools/`、`.agent-teams/`、`dist/`、`desktop/build/bin/`、`frontend/dist/`、`frontend/wailsjs/`、`node_modules/`、`*.exe`、真实配置/证书/密钥/日志均不入库；`desktop/build/` 的 4 个打包资源保持跟踪；最终提交树 203 个文件（含本报告），无预编译二进制、工具链或运行期数据。

## 6. 本轮集成清理项（均为非行为性）

| 项 | 位置 | 说明 |
|---|---|---|
| 过期源码注释（5 处） | `desktop/main.go`、`desktop/backend.go`、`desktop/frontend/src/api/wails/bridge.ts`、`desktop/frontend/src/api/types.ts`、`desktop/frontend/src/api/mock/bridge.ts` | 删除“默认后端为演示后端（mock_backend.go）/ t4 Go Mock / t5 注入”等已失效描述，改为说明唯一生产后端为 `LiveBackend`、TS Mock 仅浏览器预览；修改后桌面质量门（50 项 vitest + Go）复跑通过，前端打包产物资源名未变 |
| 文档校验值与发布状态 | `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md` | 更新为干净提交重建后的 15,242,752 字节 / `e7cef248…f90`，记录三次哈希差异与最终校验值；更新提交状态、t9 复验行、t8 历史值脚注与发布检查表 |
| QA 报告本机路径脱敏 | `tests/QA-REPORT.md` §5 观察 1 | 将具体本机目录结构片段改为“用户目录下的本机构建路径片段与用户名；具体本机路径不在报告中转录”，不改变事实与结论；另追加 §11 t9 备注（哈希历史值说明、脱敏说明、独立复验记录） |
| 新增最终验收报告 | `docs/final-acceptance.md` | 本文件；README 文档索引与 `docs/release.md` 已链接 |
| 临时产物清理 | `.tools/tmp/`、`dist`、`desktop/build/bin` | 冒烟进程全部停止；临时密钥/邀请码/数据目录/重建备份/临时 CLI 构建已删除；`.tools/tmp` 清空；仅保留被忽略的最终 `dist/GameLink.exe`、`desktop/build/bin/GameLink.exe`、前端依赖/构建缓存与 `.tools` 工具链 |

未改动：`pkg/*`、`scripts/*`、`go.mod`/`go.sum`、`docs/protocol.md`、`server/*.go` 运行时逻辑、`client/*.go` 运行时逻辑、`cmd/*/*.go`、`desktop/*.go` 运行逻辑、`desktop/frontend/src` 运行逻辑、`deploy/*`、`tests/*.go`、`.github/workflows/ci.yml`。桌面 `main.go`/`backend.go` 与 3 个前端文件仅注释改动（编译行为不变；exe 由提交后的源码重建）。

## 7. 已知限制与未实跑边界（如实披露）

以下项目**未**在当前交付环境实际执行，不得当作已验证通过（与 `docs/release.md` §5、`tests/QA-REPORT.md` §10.2 一致）：

1. **真实 WebView2 桌面窗口**：未完成 exe 启动、窗口渲染、鼠标点击流程与真实截图自动化（CUA 审批不可用/读取超时，未绕过 SmartScreen）。证据限于真实 `server` 进程 + 真实 `client.Manager` 的 App 绑定级 Go 集成测试、exe 构建/版本资源/图标/内嵌资源/哈希核对、真实二进制 CLI 黑盒冒烟；`desktop/screenshots/mock-preview/` 是浏览器 TS Mock 设计预览，不是真实运行截图。需人工在 Windows 10/11 桌面按 `desktop/README.md` 复核。
2. **Linux 专属属主保留测试**：`server/init_owner_unix_test.go`（root/普通用户/`fchown` 失败分支）在 Windows 上不编译、未执行；仅 `linux/amd64` 构建与 `GOOS=linux go vet` 通过，并有平台无关决策测试在 Windows 通过。需在 Linux 运行 `go test ./server/ -run 'TestInit|TestPreserveOwner' -count=1`。
3. **Docker / systemd 实跑**：本机无 Docker/Podman/systemd 与 WSL 发行版，未执行 `docker build`、`docker compose run/up`、容器 HEALTHCHECK、`systemctl start`、SIGTERM 优雅停机与卷属主实机验证。部署模板只通过静态断言/YAML 解析；尤其“非 root 65532 + `CAP_NET_BIND_SERVICE` 在 host 网络绑定 443/udp”依赖真实 Docker 版本，必须按 `docs/deploy-docker.md` / `docs/deploy-systemd.md` 逐项验证，必要时改用文档给出的高位端口方案。
4. **GitHub Actions 实跑**：工作流仅本地解析检查，未在 GitHub 运行；Linux `-race`、Linux 属主测试、Docker 构建、Windows 桌面 CI 打包的首次真实结果以 Actions 页面为准。
5. **`go test -race`**：当前 Windows 环境无 C 工具链，未在本机运行；并发安全由锁设计、真实并发端到端测试（6 成员并发、同机同网络同端口 TCP/UDP 并行、控制洪泛/限流）与代码审查保障，CI `race` 作业已配置。
6. **代码签名**：`GameLink.exe` 未签名，首次运行可能触发 SmartScreen；公开发布前建议 Authenticode 签名并保留/更新校验值。
7. **产物哈希非跨环境可复现**：Wails/Go 桌面构建在不同构建状态/环境下哈希会变化（三次哈希见 §2.2）；对外只以最终 `e7cef248…f90` 为准，重新构建后须同步校验文件与文档。

产品与设计限制（完整见 README「已知限制」、`docs/security.md`、`docs/protocol.md` §13）：中继服务端可见明文中继内容（非 VPN/端到端加密）；单房主主体、无 2FA/多房主/加入审核/按成员服务 ACL；邀请码持有即凭证、过期不撤销既有成员；踢人只吊销设备、不重置邀请码，纯内存模式重启丢失墓碑，更换邀请码清空墓碑；UDP 不可靠（约 >1160 字节分片，丢片即丢整条）；回环映射仅 IPv4 `127.77.0.0/16`；图形客户端仅 Windows；无自动更新器；CLI 不预编译分发。

## 8. 发布动作清单（交接 captain）

1. 以 `main` 最新提交（`4f7a922` + docs 同步提交 + 发布状态元数据提交）为发布提交，创建并推送版本标签 `v0.1.0`（本地标签已创建；仓库未配置远端，推送待维护者执行）。
2. 上传 Release 附件：`dist/GameLink.exe`（15,242,752 字节，SHA-256 `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`，当前未签名）、源码归档与 `SHA256SUMS`（均已在本地 `dist/` 生成；GitHub Release 上传待维护者执行）。
3. 源码包用 `git archive` 从发布提交生成；不要包含 `.tools/`、`node_modules/`、`desktop/frontend/dist`、`desktop/frontend/wailsjs`、`desktop/build/bin/`、`dist/` 目录本身、日志或运行期配置/密钥。
4. 如需重新构建 exe：以发布提交的干净工作区运行 `desktop/scripts/build.ps1`，把实际大小/SHA-256 同步到 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md` 与 `SHA256SUMS`；本报告 §2.2 记录的是 `4f7a922` 干净构建的值。
