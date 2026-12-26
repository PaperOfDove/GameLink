# Game Link 官方扩展目录

本目录存放 **Game Link 官方扩展清单与发布元数据**（v0.2.5）：

| 路径 | 用途 |
|---|---|
| `manifest.json` | 官方已签名清单（信封：`schema` / `algorithm` / `payload` / `signature`）。客户端只从 `main` 分支的固定 URL `https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json` 在线拉取并验签。 |
| `schema/manifest.schema.json` | 清单信封的结构化 JSON Schema（schema 1）。 |
| `schema/payload.schema.json` | 信封 `payload` 解码后的 `Manifest` 结构（schema 1；键顺序/转义/字节上限等以 `pkg/extmanifest` 为准）。 |
| `schema/package-metadata.schema.json` | 扩展包内 `extension.json`（`PackageMetadata`）的结构化 JSON Schema。 |
| `virtual-lan/` | 官方 `virtual-lan` 扩展的源码、构建/打包脚本与说明（由扩展任务维护；不在清单目录内放 zip 产物）。 |

技术契约正文：`docs/extensions.md`（清单签名、规范化、包布局、安装/更新/卸载、发布流水线）；`docs/virtual-lan.md`（VLAN 协议/数据面/IPC/helper 服务）。

## 信任根与不可手改字段

- 签名算法 `ed25519`；签名输入为 `ASCII("gamelink/ext-manifest/v1\n") || UTF-8(payload)`。客户端只信任 `pkg/extmanifest/official_key.go` 的 `OfficialPublicKeyHex` 常量（当前已配置生产公钥）；不信任清单内的任何密钥/算法/URL 覆写。
- 签名覆盖 `payload` 的**全部字节**：扩展 `id/name/description/version/release_tag/asset_name/download_url/size/sha256/min_client_version/min_server_version/platforms`、`generated_at` 与 `schema`。信封的 `schema`/`algorithm` 是严格校验的常量，不含未签名但影响行为的字段。
- `payload` 必须是规范 JSON（键按码点排序、无空白、仅 `"` `\` 与控制字符转义、仅整数），并逐字节等于 `pkg/extmanifest.CanonicalPayload` 的输出。**不要手工编辑 `manifest.json` 或 `payload` 字符串**；必须由签名工具/发布流水线重签。
- `download_url` 必须恰为 `https://github.com/PaperOfDove/GameLink/releases/download/<release_tag>/<asset_name>`；不接受其他主机、仓库、协议、查询串或片段。
- `size` 与 `sha256` 必须来自同一个最终 zip 资产的真实字节；资产只从该 GitHub Releases URL 在线下载。

## 当前官方条目（v0.2.5）

| 字段 | 值 |
|---|---|
| `id` | `virtual-lan` |
| `version` | `1.0.0` |
| `release_tag` | `ext-vlan-v1.0.0`（独立 Release，不占用主程序 tag） |
| `asset_name` | `gamelink-ext-virtual-lan-1.0.0.zip` |
| `download_url` | `https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip` |
| `min_client_version` / `min_server_version` | `0.2.5` / `0.2.5`（桌面应用版本 / 服务端版本） |
| `platforms` | `["windows"]` |
| zip 根目录必选文件 | `extension.json`、`gamelink-vlan-helper.exe`、`wintun.dll`、`LICENSE`、`THIRD_PARTY_NOTICES.txt`（可选 `wintun.sys`、`README.txt`） |

## 自动签名发布（GitHub Actions）

工作流：`.github/workflows/extension-release.yml`（`workflow_dispatch`，手动触发；不会在 push 时自动运行）。

输入：

| 输入 | 默认 | 说明 |
|---|---|---|
| `version` | `1.0.0` | 扩展语义化版本 |
| `release_tag` | `ext-vlan-v1.0.0` | 独立 Release tag；必须等于 `ext-vlan-v<version>` |
| `min_client_version` | `0.2.5` | 最低桌面客户端应用版本 |
| `min_server_version` | `0.2.5` | 最低服务端版本 |
| `dry_run` | `false` | `true` 时只构建/测试/签名/验签并保留为 runner 临时结果，不创建/更新 Release、不提交 manifest（用于演练）。 |

流程：`windows-latest` 上准备工具链并运行 `pkg/extmanifest` / `cmd/gamelink-extsign` 测试 → 调用 `extensions/virtual-lan/scripts/build-package.ps1 -Version <version> -OutFile <zip>` 构建并自测扩展包 → 上传 zip 为 workflow artifact → 第二个 job（最小 `contents: write` 权限）下载 zip → 使用 Secret `EXT_VLAN_SIGNING_KEY`（标准 base64 的 32 字节 Ed25519 种子/自洽 64 字节私钥；**从不打印**）经 `cmd/gamelink-extsign sign` 更新并重签 `extensions/manifest.json`（size/sha256/release tag/asset name/download_url/generated_at）→ 用内嵌生产公钥 `cmd/gamelink-extsign verify -in extensions/manifest.json -asset <zip>` 验证清单签名与 zip 的 SHA-256/结构/`extension.json` → 创建或更新独立 GitHub Release（tag、zip 资产 `gamelink-ext-virtual-lan-<version>.zip`、可选签名清单副本 `extensions-manifest.json`）→ 把已签名 `extensions/manifest.json` 提交并推送到 `main`。

注意：`GITHUB_TOKEN` 推送的提交不会再次触发工作流；提交信息带 `[skip ci]`。若 `main` 受保护分支规则限制 bot 直接推送，需要 captain/仓库管理员按实际保护规则处理（工作流会明确失败，不会静默跳过）。实际 GitHub Actions/Release 运行由 captain 触发并核验；未运行前一律记为 NOT RUN。

## 本地命令（离线签名/验签/包自洽检查）

在仓库根目录：

```powershell
# 1) 生成新密钥对（私钥只写入被 .gitignore 忽略的 .tools/keys/，stdout 只打印公钥 hex 与路径）
pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign keygen -private-out .tools/keys/ext-vlan-signing-key.b64 -json

# 2) 构建扩展包（由扩展任务脚本产出，不提交 zip）
pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip

# 3) 本地签名/更新清单（用本机私钥文件；CI 使用环境变量 EXT_VLAN_SIGNING_KEY）
pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign sign -in extensions/manifest.json -out extensions/manifest.json -create `
  -key-file .tools/keys/ext-vlan-signing-key.b64 -id virtual-lan -version 1.0.0 -release-tag ext-vlan-v1.0.0 `
  -asset-name gamelink-ext-virtual-lan-1.0.0.zip -min-client-version 0.2.5 -min-server-version 0.2.5 -platforms windows `
  -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json

# 4) 用内嵌官方公钥验签清单并校验 zip（大小/SHA-256/结构/extension.json 与清单一致）
pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign verify -in extensions/manifest.json `
  -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json

# 5) 契约/清单测试（包含 TestOfficialManifestFile 读取 extensions/manifest.json 用生产公钥验签）
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/extmanifest/... ./cmd/gamelink-extsign/... -count=1

# 6) 本地模拟发布流水线（等价 workflow 的 build + sign + verify；不创建 Release、不推送、不改官方 manifest）
#    -SkipBuild 复用 dist/extensions 下已有候选 zip；去掉则重新调用 build-package.ps1 构建后再签名/验签。
#    可用 -KeyFile <路径> 指定本机私钥文件；用测试密钥演练时加 -PublicKeyHex <测试公钥 hex>。
pwsh -NoProfile -File scripts/extension-release-local.ps1 -SkipBuild
```

**私钥安全**：生产私钥只保存在本机被忽略的 `.tools/keys/ext-vlan-signing-key.b64` 与 GitHub Actions Secret `EXT_VLAN_SIGNING_KEY`；不得提交、上传为 artifact、写入日志/报告/聊天或放入扩展 zip。`keygen` 从不打印私钥/种子。签名工具 `sign` 只接受 `-key-file` 或 `-key-env`（默认 `EXT_VLAN_SIGNING_KEY`），不要通过命令行参数传递私钥。

## 变更与验证边界

- 仅修改 `extensions/manifest.json` 的正式方式：使用生产私钥经工具重签（发布流水线或持有私钥的发布负责人）。修改任何 `payload` 字段（包括 `size`/`sha256`）都会使旧签名失效（`ErrInvalidSignature`）；非规范 `payload` 由 `ErrNotCanonical` 拒绝。
- 发布新扩展版本时：修改 `extensions/README.md`/清单条目（通过工具 flags）、更新 `min_*_version`、构建对应 tag 的新 zip（资产名随版本命名）、触发工作流；客户端版本需能校验新版本清单（信任根不变）。
- 本地可验证：清单规范/验签/篡改拒绝、错误密钥拒绝、zip 布局/SHA-256/`extension.json` 一致性、CLI 单元测试、模拟 workflow 步骤的自洽（见 QA/发布记录）。
- 未在本任务实跑：GitHub Actions 实际运行、`EXT_VLAN_SIGNING_KEY` secret 写入、真实 GitHub Release 创建/下载、分支保护下的 bot 推送。由 captain 在发布阶段执行并用 GitHub 实际结果核验；未运行前一律 NOT RUN。
