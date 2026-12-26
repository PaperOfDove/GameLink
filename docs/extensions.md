# Game Link 官方扩展框架与发布契约（v0.2.5）

> 适用范围：Game Link v0.2.5 官方扩展框架（客户端桌面 0.2.5、服务端 0.2.5、gamelink/2 不升协议版本）。
> 共享实现：`pkg/extmanifest`（清单验签/规范化/包校验）；共享协议能力与 VLAN 数据面见 [protocol.md](protocol.md) 第 15 章与 [virtual-lan.md](virtual-lan.md)。
> 本文档是技术契约；用户手册、发布说明与验收记录由文档/QA 任务维护。本任务只定义并实现共享校验包与契约，**不生成生产密钥、不写 workflow、不创建 Release、不触发真实 GitHub 下载**；这些由后续任务与 captain 执行，真实外部环境结果不得写成已通过。

## 1. 原则与范围

- **唯一官方来源**：扩展清单只从仓库 `main` 分支的 `extensions/manifest.json` 在线拉取；扩展包只从该清单签名指定的 GitHub Releases 资产在线下载。**不支持离线安装包、第三方源、镜像、自定义 URL 或本地替代清单**；下载失败只提示错误，不回退到其他来源。
- **密码学信任根**：清单使用 **Ed25519** 签名；客户端只信任内嵌在源码里的官方公钥常量（`pkg/extmanifest/official_key.go` 的 `OfficialPublicKeyHex`），不信任清单自带的密钥/算法/URL。扩展 zip 使用清单签名覆盖的 **SHA-256** 与字节数校验。
- **仅手动触发**：下载、安装、更新、卸载只在用户手动点击后执行；**不得后台自动更新**。安装/更新过程静默（不走向导），但失败必须清晰提示并保留原状态。
- **仅官方扩展**：v0.2.5 官方目录只包含 `virtual-lan` 扩展 `1.0.0`（Windows）。未通过验签/哈希/元数据校验的包不得解压落盘或执行。
- **不执行未验证代码**：验签、版本/兼容校验、SHA-256、zip 结构与 `extension.json` 一致性全部通过后才允许原子安装；安装只写文件、不运行包内程序。UAC 提权仅用于调用**已验签并已安装到受保护目录**的 `gamelink-vlan-helper.exe` 的 `install`/`uninstall` 子命令。
- **生产私钥绝不入库**：生产私钥只保存在本机被 `.gitignore` 忽略的 `.tools/keys/` 与 GitHub Actions Secret；不得出现在仓库、构建产物、扩展包、日志、QA 报告或聊天消息中。仓库内测试只使用固定合成种子。

## 2. 固定官方常量

| 常量（`pkg/extmanifest`） | 值 |
|---|---|
| `OfficialRepo` | `PaperOfDove/GameLink` |
| `OfficialManifestURL` | `https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json` |
| `OfficialReleaseDownloadBase` | `https://github.com/PaperOfDove/GameLink/releases/download/` |
| `ExtensionIDVirtualLAN` | `virtual-lan` |
| `ExtensionVersionVirtualLAN` | `1.0.0` |
| `VLANReleaseTag` | `ext-vlan-v1.0.0`（独立 GitHub Release，不属于主程序 tag） |
| `VLANAssetName` | `gamelink-ext-virtual-lan-1.0.0.zip` |
| `VLANHelperExecutable` | `gamelink-vlan-helper.exe` |
| `VLANServiceName` | `GameLinkVlanHelper` |
| `VLANWintunDLL` | `wintun.dll` |
| `EnvelopeSchema` / `PayloadSchema` | `1` / `1` |
| `AlgorithmEd25519` | `ed25519` |
| `SignatureDomain` | `gamelink/ext-manifest/v1\n`（ASCII，含换行） |

常量位于 `pkg/extmanifest/extmanifest.go` 与 `pkg/extmanifest/package.go`，不得随意改动；测试 `TestOfficialConstantsAndURL` 固定断言。

**官方公钥**：`pkg/extmanifest/official_key.go`：

```go
const OfficialPublicKeyHex = "5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa"
```

- 当前常量已于 2026-12-27 由 `extension-release-pipeline` 生成并填入生产 Ed25519 公钥（hex 即公钥，非秘密）；对应私钥仅存于本机被忽略的 `.tools/keys/ext-vlan-signing-key.b64` 与 GitHub Actions Secret `EXT_VLAN_SIGNING_KEY`，绝不入库/打印。
- 空串表示尚未配置：`OfficialPublicKey()` 与 `VerifyOfficial()` 返回 `ErrNoOfficialKey`；客户端必须提示“官方扩展签名公钥未配置”并拒绝安装任何扩展，不得降级跳过验签。
- 非空时必须为 64 位小写十六进制、非全零的 Ed25519 公钥；修改该常量等同于更换官方信任根，必须同步重签官方清单、重建并发布客户端。
- `VerifyOfficial(raw)` = `OfficialPublicKey()` + `Verify(pub, raw)`；桌面后端应只使用 `VerifyOfficial`（或先取 `OfficialPublicKey` 再 `Verify`）校验官方清单。

## 3. 清单文件与签名信封

官方清单位于仓库 `main`：`extensions/manifest.json`，内容是一个严格 JSON 信封：

```json
{
  "schema": 1,
  "algorithm": "ed25519",
  "payload": "<规范 JSON 字符串：Manifest 的规范化序列化>",
  "signature": "<128 位小写 hex：Ed25519 签名>"
}
```

- `schema` 必须为 `1`（否则 `ErrUnsupportedSchema`）。
- `algorithm` 必须为 `"ed25519"`。
- `payload` 是字符串（UTF-8）；解码后的字节必须是**规范 JSON**（§4），≤ `MaxPayloadBytes = 256 KiB`。
- `signature` 是 128 位小写十六进制（64 字节 Ed25519 签名）。
- 信封文件大小必须为 `1..MaxEnvelopeBytes = 1 MiB`；解码使用严格模式：**未知字段拒绝**（`ErrInvalidEnvelope`）、尾随数据拒绝、`payload` 必须为字符串。
- 信封中的 `schema`/`algorithm` 不受签名覆盖，仅作为严格校验的信封常量；任何安全语义都由 `payload` 内的字段决定。**不存在“未签名但影响行为”的字段**：扩展条目全部字段、大小、SHA-256、下载 URL、最低版本都在 `payload` 中。
- 签名输入（`SigningInput`）：`ASCII("gamelink/ext-manifest/v1\n") || payload 字符串的 UTF-8 原始字节`。**不覆盖信封其他字段**。
- 签名编码：`ed25519.Sign(priv, SigningInput(payloadBytes))` 的 64 字节按**小写十六进制**（`hex.EncodeToString`）写入 `signature`；验签要求恰好 128 位小写 hex（大写或长度不符直接 `ErrInvalidSignature`）。

## 4. Payload 规范化（规范 JSON）

`CanonicalizeJSON(data)` 将 JSON 文本规范化为签名载荷字节；`CanonicalPayload(m)` = `Validate(m)` 后对 `json.Marshal(m)` 做同一规范化。规则（与 `pkg/extmanifest/canonical.go` 及测试向量一致）：

1. 编码 UTF-8；禁止 UTF-8 BOM、非法 UTF-8；最大 `MaxPayloadBytes = 256 KiB`；最大嵌套 32 层。
2. 对象键按 Unicode 码点（等价 UTF-8 字节序）升序排列；数组保持原顺序；对象/数组内不输出任何空白；`:` 与 `,` 后无空格。
3. 字符串输出原始 UTF-8 字符；仅转义：`"` → `\"`、`\` → `\\`、U+0000..U+001F 控制字符 → 小写 `\u00xx`（**所有控制字符统一用 `\u00xx`**，包括 `\n`、`\t`、`\b` 等，不输出短转义）。`/`、`<`、`>`、`&`、非 ASCII 字符、U+2028/U+2029 原样输出，不转义。
4. 数字：仅允许十进制整数（`int64` 范围，`-9223372036854775808..9223372036854775807`）；拒绝小数、指数、前导零、`-0`、溢出。布尔/null 输出 `true`/`false`/`null`。
5. 拒绝重复对象键（`ErrInvalidPayload`）、尾随数据/尾随值、非法转义。
6. 输出可再次规范化且逐字节不变；`Verify` 要求信封 `payload` 字节**逐字节等于** `CanonicalizeJSON(payload)`，否则 `ErrNotCanonical`（即使签名有效）。

示例：

```text
输入: {"b": 1, "a": [3, {"z": true, "y": null}], "c": "A\/\n<>&é"}
规范: {"a":[3,{"y":null,"z":true}],"b":1,"c":"A/\u000a<>&é"}
```

（上例第二行中 `\u000a` 为 6 个 ASCII 字符：反斜杠、`u`、`0`、`0`、`0`、`a`。）

## 5. Payload（`Manifest`）结构

字段名固定 snake_case（Go 结构体标签见 `pkg/extmanifest/extmanifest.go`）：

```json
{
  "schema": 1,
  "generated_at": 1800000000,
  "extensions": [
    {
      "id": "virtual-lan",
      "name": "虚拟局域网",
      "description": "通过 Game Link 组起 IPv4 虚拟局域网",
      "version": "1.0.0",
      "release_tag": "ext-vlan-v1.0.0",
      "asset_name": "gamelink-ext-virtual-lan-1.0.0.zip",
      "download_url": "https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip",
      "size": 12345678,
      "sha256": "<zip 的 SHA-256：64 位小写 hex>",
      "min_client_version": "0.2.5",
      "min_server_version": "0.2.5",
      "platforms": ["windows"]
    }
  ]
}
```

上例中 `size`/`sha256` 为占位示例，**实际值由发布流水线对最终 zip 计算后签署**；清单位于 `extensions/manifest.json` 时，`payload` 字段内的字符串是上表对象的规范序列化，不是可读缩进 JSON。

### 5.1 顶层字段

| 字段 | 类型 | 约束 |
|---|---|---|
| `schema` | int | 必须为 `1`；否则 `ErrUnsupportedSchema` |
| `generated_at` | int64 | Unix 秒，必须 `> 0` |
| `extensions` | array | 必须存在（非 `null`）；`0..MaxExtensions(32)` 条；`id` 唯一；空数组合法（客户端找不到 `virtual-lan` 时视为无可用扩展，不安装） |

### 5.2 `Extension` 条目字段

| 字段 | 类型 | 约束（`Extension.Validate` 强制） |
|---|---|---|
| `id` | string | 2..48 字节；首字符小写 ASCII 字母；其余小写字母/数字/`-`；不允许连续/首尾 `-` |
| `name` | string | 非空、≤128 UTF-8 字节、无首尾空白、无控制字符；允许非 ASCII |
| `description` | string | 非空、≤512 UTF-8 字节、无首尾空白、无控制字符 |
| `version` | string | 语义化版本 `MAJOR.MINOR.PATCH`（仅十进制、无前导零、三段）；`virtual-lan` 为 `1.0.0` |
| `release_tag` | string | 1..64 字节；首字符 ASCII 字母/数字；其余字母/数字/`.`/`_`/`-`；不含 `..`；`virtual-lan 1.0.0` 必须为 `ext-vlan-v1.0.0` |
| `asset_name` | string | 1..96 字节；安全文件名（同上字符集、首字符字母/数字、不含 `..`）且以 `.zip` 结尾；`virtual-lan 1.0.0` 必须为 `gamelink-ext-virtual-lan-1.0.0.zip` |
| `download_url` | string | **必须恰等于** `OfficialReleaseDownloadBase + release_tag + "/" + asset_name`（`DownloadURLFor`）。只允许 `https://github.com/PaperOfDove/GameLink/releases/download/<tag>/<asset>`；其他主机/仓库/协议/查询串/片段/路径穿越一律拒绝 |
| `size` | int64 | `1..MaxExtensionPackageSize(64 MiB)`；zip 字节数 |
| `sha256` | string | 64 位小写十六进制（`hex.DecodeString` 合法） |
| `min_client_version` | string | 语义化版本；与桌面客户端应用版本比较（v0.2.5 官方条目为 `0.2.5`） |
| `min_server_version` | string | 语义化版本；与服务端版本比较（v0.2.5 官方条目为 `0.2.5`） |
| `platforms` | array | 1..4 个唯一值；v0.2.5 仅允许 `"windows"` |

`virtual-lan` 1.0.0 的**精确清单值**（除 `size`/`sha256` 由产物决定、`generated_at`/`name`/`description` 可本地化外）：

- `id=virtual-lan`、`version=1.0.0`、`release_tag=ext-vlan-v1.0.0`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`；
- `download_url=https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip`；
- `min_client_version=0.2.5`、`min_server_version=0.2.5`、`platforms=["windows"]`。

## 6. 验签 API、步骤与错误类型

```go
func Verify(pub ed25519.PublicKey, raw []byte) (*VerifiedManifest, error)
func VerifyOfficial(raw []byte) (*VerifiedManifest, error) // 使用 OfficialPublicKeyHex
func OfficialPublicKey() (ed25519.PublicKey, error)
func ParsePublicKeyHex(s string) (ed25519.PublicKey, error)
```

`Verify` 严格按以下顺序执行（任一步失败即拒绝，不产生受信结果）：

1. 公钥长度必须 32 字节（`ErrInvalidPublicKey`）；信封字节数 `1..MaxEnvelopeBytes`（`ErrEnvelopeTooLarge`）。
2. 严格解码信封（未知字段/尾随数据/类型错误 → `ErrInvalidEnvelope`）；`schema==1`（`ErrUnsupportedSchema`）；`algorithm=="ed25519"`（`ErrInvalidEnvelope`）；`payload` 长度 1..`MaxPayloadBytes`。
3. 签名 hex 必须 128 位小写（否则 `ErrInvalidSignature`）；`ed25519.Verify(pub, SigningInput(payloadBytes), sig)` 失败 → `ErrInvalidSignature`。
4. `CanonicalizeJSON(payloadBytes)` 必须成功（否则 `ErrInvalidPayload`），且输出与 `payloadBytes` 逐字节相等（否则 `ErrNotCanonical`）。
5. 严格解析 `payload` 为 `Manifest`（未知字段/尾随数据/非法 JSON → `ErrInvalidPayload`），执行 `Manifest.Validate()`（schema 不匹配同时匹配 `ErrUnsupportedSchema`，其他字段错误匹配 `ErrInvalidPayload`）。
6. 成功返回 `*VerifiedManifest{Manifest, Payload（规范字节副本）, Signature（64 字节）}`；`Extension(id)` 查找条目。

错误哨兵（`pkg/extmanifest`，`errors.Is` 可判定）：

| 哨兵 | 含义 |
|---|---|
| `ErrEnvelopeTooLarge` | 信封为空或超过 1 MiB |
| `ErrInvalidEnvelope` | 信封 JSON/未知字段/算法/payload 类型或长度非法 |
| `ErrUnsupportedSchema` | 信封或载荷 schema 不是 1（包元数据 schema 同理） |
| `ErrInvalidSignature` | 签名格式非法或 Ed25519 验签失败 |
| `ErrNotCanonical` | 有效签名覆盖的 payload 不是规范 JSON |
| `ErrInvalidPayload` | 载荷 JSON 非法、含不支持的值/未知字段，或条目字段校验失败 |
| `ErrNoOfficialKey` | 内嵌官方公钥尚未配置 |
| `ErrInvalidPublicKey` | 公钥长度/hex/全零非法 |
| `ErrInvalidSemver` | 版本号不是严格 `MAJOR.MINOR.PATCH` |
| `ErrInvalidSigningKey` | 签名私钥文本非法（仅签名工具/测试使用） |
| `ErrIncompatibleClient` / `ErrIncompatibleServer` | 客户端/服务端版本低于条目的最低要求 |
| `ErrPackageSizeMismatch` / `ErrPackageHashMismatch` | 下载包字节数或 SHA-256 与已签名条目不符 |
| `ErrInvalidPackage` | zip 结构/条目不允许、缺失必选文件、读取失败或 zip 损坏 |
| `ErrInvalidPackageMetadata` | `extension.json` 非法（schema/字段/未知字段/超限） |
| `ErrPackageMismatch` | `extension.json` 与已签名清单条目不一致，或验证器不支持的条目 |

注意：被篡改但仍是合法规范 JSON 的 `payload` 会先触发 `ErrInvalidSignature`；被篡改的 `extension.json`（包内）由清单 SHA-256 先拦截为 `ErrPackageHashMismatch`。客户端对任何错误都必须拒绝安装/更新并保留旧版本。

## 7. 签名工具与 Secret 格式（契约）

`pkg/extmanifest` 提供签名辅助（仅供离线签名工具、测试与 CI 使用；客户端不得调用签名函数）：

```go
func CanonicalPayload(m *Manifest) ([]byte, error)
func SignPayload(priv ed25519.PrivateKey, canonicalPayload []byte) (string, error)
func BuildSignedEnvelope(priv ed25519.PrivateKey, m *Manifest) ([]byte, error)
func ParseSigningSeedBase64(s string) (ed25519.PrivateKey, error)
```

- `SignPayload` 只接受规范字节（否则 `ErrNotCanonical`），返回 128 位小写 hex 签名。
- `BuildSignedEnvelope` 规范化并签名清单，返回带缩进换行的清单文件 JSON（字段顺序 `schema, algorithm, payload, signature`）。
- GitHub Actions Secret：名称 **`EXT_VLAN_SIGNING_KEY`**（由 `extension-release-pipeline` workflow 读取；不得打印/回显）。
  - 值为**标准 base64**（允许首尾空白/换行；无 padding 的 raw base64 也接受）编码的 **32 字节 Ed25519 种子**（推荐）或 **64 字节 Ed25519 私钥**（seed||public，必须自洽）。
  - 解析失败/长度不符/64 字节不自洽 → `ErrInvalidSigningKey`；`ParseSigningSeedBase64` 是唯一约定的 secret 解码入口。
- 离线签名工具（发布任务实现）必须：读取已签名清单 payload → 更新扩展条目（产物 `size`/`sha256`）→ `CanonicalPayload` → 签名 → 写回 `extensions/manifest.json`；**不把私钥写入命令输出、日志或产物**。
- 生产密钥生成：`crypto/rand` 32 字节种子 → `ed25519.NewKeyFromSeed`；公钥 hex 写入 `pkg/extmanifest/official_key.go` 的 `OfficialPublicKeyHex`；私钥只写 `.tools/keys/`（被忽略）与 captain 写入的 Actions secret。**本契约文档与仓库不包含生产私钥或真实生产签名**。

## 8. 版本兼容与更新判定

- 版本号一律为严格 `MAJOR.MINOR.PATCH`（无 `v` 前缀、无预发布/构建后缀）。`CompareSemver(a,b)` 数值比较三段；`VersionAtLeast(current, minimum)` 返回 `current >= minimum`。
- `min_client_version`：与**桌面客户端应用版本**比较（v0.2.5 桌面为 `0.2.5`；客户端核心/CLI 2.0.5 随该桌面版本打包）。
- `min_server_version`：与已连接的**服务端版本**比较（v0.2.5 服务端为 `0.2.5`，同时以服务端 VLAN 能力通告为准）。
- `Extension.CompatibleWith(clientVersion, serverVersion)`：客户端版本不足 → `ErrIncompatibleClient`；服务端版本不足 → `ErrIncompatibleServer`；版本号非法 → `ErrInvalidSemver`。检查顺序为先客户端后服务端。
- 兼容且平台匹配后：若本地未安装 → 可安装；已安装同版本且完整 → 已安装/可启用；清单 `version` 较本地高 → 可更新；较本地低 → 不回退（按本地版本为准，不自动降级）；相同 → 无更新。**更新只由用户点击触发**，不使用清单 `generated_at` 自动升级。
- 服务端是否支持 VLAN 以 `SERVER_HELLO.capabilities` 含 `"vlan"`（或 `CAPABILITY_QUERY` 结果）为准；服务端不支持时扩展页提示需升级服务端，不得尝试启用 helper 转发。见 [virtual-lan.md](virtual-lan.md)。

## 9. 扩展包（zip）布局与 `extension.json`

### 9.1 zip 布局（v1 `virtual-lan` 1.0.0）

zip 根目录**仅允许**下列普通文件条目（不允许子目录、目录条目、符号链接、加密条目、重复名、大小写变体、`\` 或 `/`、`..`、绝对路径）：

| 条目 | 必选 | 说明 |
|---|---|---|
| `extension.json` | 是 | 包元数据（§9.2）；≤ `MaxPackageMetadataBytes(64 KiB)` |
| `gamelink-vlan-helper.exe` | 是 | helper/service 可执行文件（Windows，amd64；真实 PE/Wintun 实现由扩展任务提供） |
| `wintun.dll` | 是 | 官方固定版本的 Wintun DLL（随包分发许可证/第三方声明） |
| `LICENSE` | 是 | Game Link/扩展许可证文本 |
| `THIRD_PARTY_NOTICES.txt` | 是 | 第三方声明（含 Wintun 许可证） |
| `wintun.sys` | 否 | 如所选 Wintun 分发需要独立驱动文件 |
| `README.txt` | 否 | 可选说明 |

其他任何条目拒绝（`ErrInvalidPackage`）。zip 条目数 `1..MaxVLANPackageEntries(16)`；单文件解压后 ≤ `MaxVLANPackageFileBytes(128 MiB)`；总解压 ≤ `MaxVLANPackageUncompressedBytes(256 MiB)`。包内不要求也不允许签名文件；签名来自清单。

### 9.2 `extension.json`（`PackageMetadata`）

```json
{
  "schema": 1,
  "id": "virtual-lan",
  "version": "1.0.0",
  "name": "虚拟局域网",
  "description": "通过 Game Link 组起 IPv4 虚拟局域网",
  "platforms": ["windows"],
  "min_client_version": "0.2.5",
  "min_server_version": "0.2.5",
  "helper_executable": "gamelink-vlan-helper.exe",
  "service_name": "GameLinkVlanHelper",
  "wintun_dll": "wintun.dll"
}
```

- `ParsePackageMetadata(data)` 严格解析（≤64 KiB、拒绝未知字段/尾随数据）并校验。
- 通用约束：`schema==1`；`id`、`version`、`name`、`description`、`platforms`、最低版本同 §5.2；`helper_executable` 为安全 `.exe` 文件名（无路径、首字符字母/数字、不含 `..`、≤64 字节）；`service_name` 以字母开头、仅字母/数字/`_`/`-`/`.`、≤64 字节；`wintun_dll` 必须为 `wintun.dll`。
- `PackageMetadata.MatchesExtension(entry)` 强制：`id`、`version`、`min_client_version`、`min_server_version` 与清单条目**逐字相等**；`platforms` 集合相等；对 `virtual-lan` 还要求 `helper_executable=="gamelink-vlan-helper.exe"`、`service_name=="GameLinkVlanHelper"`、`wintun_dll=="wintun.dll"`。`name`/`description` 不要求逐字一致（用户可见文本以已签名清单为准，扩展页显示清单文本）。

### 9.3 包校验 API

```go
func (e Extension) VerifyPackage(data []byte) error
func VerifyVLANPackage(data []byte, entry Extension) (*PackageMetadata, error)
```

- `VerifyPackage`：先比较 `len(data)` 与 `entry.size`（`ErrPackageSizeMismatch`），再比较 SHA-256（`ErrPackageHashMismatch`）。
- `VerifyVLANPackage`：先 `VerifyPackage`；要求条目为 `virtual-lan 1.0.0`（否则 `ErrPackageMismatch`）；打开 zip 并按 §9.1 校验每个条目（拒绝目录/链接/加密/重复/大小写变体/未知条目/超限；实际读取校验 CRC 与声明大小）；要求全部必选文件存在；解析 `extension.json` 并 `MatchesExtension`；返回元数据。它**不写磁盘、不执行任何程序**。
- 桌面后端在下载后**必须**先 `VerifyOfficial`（清单）→ `entry.VerifyPackage`（大小+SHA-256）→ `VerifyVLANPackage`（zip 结构+元数据）→ 再安全解压。任一步失败：不落盘/不切换版本、清理临时文件、保留已安装旧版本并提示错误。
- 解压落盘时仍须自行防御路径穿越/符号链接/重复条目并限制总大小（不得仅依赖 zip 库默认行为）；安装到用户扩展目录的临时目录后原子重命名切换（见 §10）。

## 10. 客户端安装/更新/卸载行为契约（桌面实现）

目录约定：

- 用户扩展目录（桌面管理）：`%APPDATA%\GameLink\extensions\virtual-lan\<version>\`（只含经验证并解压的扩展包文件）。
- 服务安装目录（helper `install` 提权写入）：`%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\`（见 [virtual-lan.md](virtual-lan.md) §12）。

必须满足的行为：

1. **清单刷新**：仅 `GET OfficialManifestURL`（HTTPS、超时/取消、不跟随到非官方主机的重定向或重定向后仍要求最终来源校验；失败提示，不缓存回退到其他来源）。用户打开扩展页/点击刷新/点击安装时在线获取并 `VerifyOfficial`；没有合法签名清单时不得展示可安装状态。
2. **安装**（用户点击）：校验清单签名 → 选取 `id=="virtual-lan"` 的条目 → `SupportsPlatform("windows")` → `CompatibleWith(桌面版本, 服务端版本)` → 下载 `entry.download_url`（唯一官方 GitHub Releases URL，HTTPS；不访问其他来源）→ `VerifyVLANPackage` → 安全解压到 `%APPDATA%\GameLink\extensions\virtual-lan\<version>\` 的临时目录 → 原子切换/重命名；成功后记录安装版本与文件摘要；失败清理临时文件，不覆盖旧版本。
3. **更新**（用户点击）：仅当清单版本高于已安装版本且当前扩展未被占用时执行；先下载并完整校验新版本到独立临时目录；安装新用户目录；若服务已安装/已启用，调用新版本 helper 的提权 `install --user-sid <SID>` 更新服务（失败保留旧用户版本并回滚/恢复到旧服务，若服务已被更新则重新 `install` 旧版本）；成功后写入新版本状态。不得自动后台更新，不得降级。
4. **启用/停用**（用户点击）：扩展可执行文件必须位于已验证的用户扩展目录且版本与记录一致；首次启用/服务版本不匹配时 UAC 调起 `install`；停用仅通过 IPC `disable` 停用适配器/规则，保留服务。详见 [virtual-lan.md](virtual-lan.md)。
5. **卸载**（用户点击，明确不可逆确认）：先停用并断开 helper 会话；若服务已安装，提权调用 `gamelink-vlan-helper.exe uninstall`（停服务、清规则/适配器、删服务与 Program Files 目录）；删除 `%APPDATA%\GameLink\extensions\virtual-lan\` 与本机安装状态；失败必须提示并报告哪些步骤未完成，不谎报已卸载。卸载只移除官方扩展管理的内容，不乱删其他用户文件。
6. **状态机**：未安装 / 已安装未启用 / 已启用（运行中）/ 已停用 / 可更新 / 需要升级服务端 / 错误（签名/哈希/解压/UAC/IPC/服务端不支持等，保留具体错误信息与日志原文）。日志/错误文本不得被文案精简改写；错误提示必须可定位（错误码 + 原因）。
7. **禁止**：执行未验签清单指向的 URL/程序；从本地文件/第三方镜像安装；跳过 SHA-256/大小校验；静默自动更新；在服务端版本不足或平台非 Windows 时假装可用。

## 11. 发布流水线契约（由 extension-release-pipeline 实现）

契约固定以下接口（具体 workflow YAML/脚本由发布任务实现与验证）：

- **Secret**：GitHub Actions Secret 名 `EXT_VLAN_SIGNING_KEY`，格式同 §7（标准 base64 的 32 字节 Ed25519 种子；推荐）。工作流不得在日志中打印 secret、私钥或完整命令行含密钥的内容；不把私钥写入 artifact。
- **触发**：`workflow_dispatch`（手动；输入 version/tag 等按发布任务设计），运行于 `windows-latest`。
- **构建**：调用扩展任务（ext-dev）的构建/打包脚本生成 zip，命名 `gamelink-ext-virtual-lan-1.0.0.zip`，布局符合 §9；计算 `size` 与 `sha256`。
- **签名**：用 `EXT_VLAN_SIGNING_KEY` + `pkg/extmanifest`（或与之一致的签名 CLI）更新 `extensions/manifest.json`（`virtual-lan` 条目 `size`/`sha256`），`BuildSignedEnvelope` 产出的信封写回清单；验证 `VerifyOfficial` 通过（官方公钥为仓库内当前常量；首次发布前须先由发布任务填入公钥并提交，或按发布任务约定顺序完成）。
- **发布**：创建/更新独立 GitHub Release，tag **`ext-vlan-v1.0.0`**（按版本），上传 zip 资产（名称与清单 `asset_name` 一致）与可选清单副本；**随后**把已签名 `extensions/manifest.json` 提交到 `main`（contents: write；使用 `github.token`；最小权限；避免循环触发；不输出私钥）。
- **顺序约束**：先确保 Release 资产已上传并可下载，再更新 main 上的清单指向它；清单中的 `download_url` 必须与 Release tag/资产名严格一致；`size`/`sha256` 必须来自同一 zip 字节。
- **真实运行边界**：本契约任务不执行 workflow、不创建 Release、不写 secret；实际 GitHub 下载/签名发布必须在发布阶段执行并如实记录（未执行前一律标注 NOT RUN）。
- **本地等价验证（发布/QA 可做）**：用合成测试密钥生成测试清单/测试 zip 走 `BuildSignedEnvelope`→`VerifyOfficial`/`Verify` 失败/成功路径；生产公钥填入后验证 `OfficialPublicKey()` 有效且不能验证测试签名。
- **已落地实现（t2）**：签名/验签/密钥生成 CLI `cmd/gamelink-extsign`（`keygen`/`sign`/`verify`，`sign` 支持 `-key-file` 或 `-key-env EXT_VLAN_SIGNING_KEY`，从不打印密钥）；`extensions/manifest.json` 与 `extensions/schema/*.json`、`extensions/README.md`；`.github/workflows/extension-release.yml`（`workflow_dispatch` 输入 `version`/`release_tag`/`min_client_version`/`min_server_version`/`dry_run`，build job 只读 + release job 最小 `contents: write`）；本地等价演练脚本 `scripts/extension-release-local.ps1`。真实 GitHub Actions/Release 仍未运行（NOT RUN），由 captain 在发布阶段写入 secret、触发并核验。

## 12. 共享 API 速查（`pkg/extmanifest`）

| 符号 | 说明 |
|---|---|
| `Manifest`、`Extension`、`Envelope`、`VerifiedManifest`、`PackageMetadata`、`Semver` | 清单/信封/包元数据/解析版本类型 |
| `ExtensionIDVirtualLAN`、`ExtensionVersionVirtualLAN`、`VLANReleaseTag`、`VLANAssetName`、`VLANHelperExecutable`、`VLANServiceName`、`VLANWintunDLL`、`PlatformWindows`、`OfficialManifestURL`、`OfficialRepo`、`OfficialReleaseDownloadBase` | 固定量 |
| `DownloadURLFor`、`OfficialPublicKey`、`OfficialPublicKeyHex`、`ParsePublicKeyHex`、`Verify`、`VerifyOfficial` | 清单验证 |
| `CanonicalizeJSON`、`CanonicalPayload`、`SignPayload`、`BuildSignedEnvelope`、`SigningInput`、`ParseSigningSeedBase64` | 规范化/签名（离线工具与测试） |
| `ParseSemver`、`CompareSemver`、`VersionAtLeast`、`Extension.CompatibleWith`、`Extension.SupportsPlatform` | 版本/平台兼容 |
| `Extension.VerifyPackage`、`VerifyVLANPackage`、`ParsePackageMetadata`、`PackageMetadata.Validate`、`PackageMetadata.MatchesExtension`、`VLANRequiredFiles`、`VLANOptionalFiles`、`IsAllowedVLANPackageFile` | 扩展包/元数据校验 |
| `ErrEnvelopeTooLarge`、`ErrInvalidEnvelope`、`ErrUnsupportedSchema`、`ErrInvalidSignature`、`ErrNotCanonical`、`ErrInvalidPayload`、`ErrNoOfficialKey`、`ErrInvalidPublicKey`、`ErrInvalidSemver`、`ErrInvalidSigningKey`、`ErrIncompatibleClient`、`ErrIncompatibleServer`、`ErrPackageSizeMismatch`、`ErrPackageHashMismatch`、`ErrInvalidPackage`、`ErrInvalidPackageMetadata`、`ErrPackageMismatch` | 错误哨兵 |

测试：`pwsh -NoProfile -File scripts/go.ps1 test ./pkg/extmanifest/ -count=1`（`canonical_test.go`、`extmanifest_test.go`、`package_test.go`）。所有测试密钥/摘要/版本均为合成数据。
