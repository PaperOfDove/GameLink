package extmanifest

import (
	"crypto/ed25519"
	"fmt"
)

// OfficialPublicKeyHex 是 Game Link 官方扩展清单签名公钥（Ed25519，32 字节 = 64 位小写十六进制）。
//
// 该常量由 extension-release-pipeline 生成的生产 Ed25519 公钥填入（2026-12-27）；
// 生产私钥绝不进入仓库/构建产物/日志，只保存于本机被忽略的 .tools/keys/ext-vlan-signing-key.b64
// 与 GitHub Actions Secret（EXT_VLAN_SIGNING_KEY，标准 base64 的 32 字节种子）。
// 空串表示尚未配置：VerifyOfficial 返回 ErrNoOfficialKey（客户端应提示清单公钥未配置，不安装任何扩展）。
//
// 修改此常量即更换官方信任根；必须同步重新签署官方清单并重建/发布客户端。
const OfficialPublicKeyHex = "5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa"

// OfficialPublicKey 解析内嵌的官方扩展清单签名公钥。未配置返回 ErrNoOfficialKey。
func OfficialPublicKey() (ed25519.PublicKey, error) {
	if OfficialPublicKeyHex == "" {
		return nil, ErrNoOfficialKey
	}
	pub, err := ParsePublicKeyHex(OfficialPublicKeyHex)
	if err != nil {
		return nil, fmt.Errorf("official public key: %w", err)
	}
	return pub, nil
}

// VerifyOfficial 用内嵌官方公钥验证并解析官方清单原文（等价于 OfficialPublicKey + Verify）。
func VerifyOfficial(raw []byte) (*VerifiedManifest, error) {
	pub, err := OfficialPublicKey()
	if err != nil {
		return nil, err
	}
	return Verify(pub, raw)
}
