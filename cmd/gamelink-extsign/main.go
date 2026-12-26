// Command gamelink-extsign 是 Game Link 官方扩展清单的离线签名/验签工具。
//
// 它只复用 pkg/extmanifest 的规范 JSON、Ed25519 签名与扩展包校验规则：
//   - keygen：生成 Ed25519 密钥对（crypto/rand）；私钥仅写入 -private-out 指定文件（base64 种子，0600），
//     标准输出只打印公钥 hex 与私钥文件路径，绝不打印私钥/种子内容。
//   - sign：读取/创建扩展清单载荷，更新条目（版本、Release tag、资产文件名、zip 的 size/SHA-256、最低版本），
//     规范化并签名输出已签名信封（extensions/manifest.json）。私钥来自 -key-file 或环境变量（-key-env，默认
//     EXT_VLAN_SIGNING_KEY）；推荐在 CI 用环境变量，绝不通过命令行参数传递私钥。
//   - verify：用内嵌官方公钥（或 -pubkey-hex 指定的公钥）验签清单；可选同时校验 zip 资产（大小/SHA-256/
//     结构/extension.json 与清单条目一致）。
//
// 退出码：0 成功；1 校验/操作失败；2 用法错误。所有错误只输出错误码/说明与文件路径，不输出密钥材料。
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/game-link/game-link/pkg/extmanifest"
)

const defaultKeyEnv = "EXT_VLAN_SIGNING_KEY"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func usage(w io.Writer) {
	fmt.Fprint(w, `gamelink-extsign - Game Link official extension manifest signing/verification tool

Usage:
  gamelink-extsign keygen -private-out <path> [-force] [-json]
  gamelink-extsign sign   -out <manifest.json> [-in <manifest.json>] [-create]
                          [-key-file <path> | -key-env <ENV>] [-id <extension-id>]
                          [-asset <zip>] [-version <X.Y.Z>] [-release-tag <tag>]
                          [-asset-name <name.zip>] [-min-client-version <X.Y.Z>]
                          [-min-server-version <X.Y.Z>] [-platforms windows]
                          [-name <text>] [-description <text>]
                          [-generated-at <unix-seconds>] [-json]
  gamelink-extsign verify -in <manifest.json> [-pubkey-hex <64-hex>] [-asset <zip>]
                          [-id <extension-id>] [-json]

The signing key is read from -key-file or environment variable -key-env
(default EXT_VLAN_SIGNING_KEY) and is never printed.
`)
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "keygen":
		return runKeygen(args[1:], stdout, stderr)
	case "sign":
		return runSign(args[1:], getenv, stdout, stderr)
	case "verify":
		return runVerify(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "error: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

// writeFileAtomic 以同目录临时文件 + Sync + rename 原子写入（私钥 0600；清单 0644）。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gamelink-extsign-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

type keygenResult struct {
	PublicKeyHex   string `json:"public_key_hex"`
	PrivateKeyFile string `json:"private_key_file"`
}

func runKeygen(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	privateOut := fs.String("private-out", "", "path to write the base64 Ed25519 seed (required; never printed)")
	force := fs.Bool("force", false, "overwrite an existing private-out file")
	jsonOut := fs.Bool("json", false, "print result as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "error: unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if strings.TrimSpace(*privateOut) == "" {
		fmt.Fprintln(stderr, "error: -private-out is required (the private key is only written to that file)")
		return 2
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := io.ReadFull(rand.Reader, seed); err != nil {
		fmt.Fprintf(stderr, "error: generate key: %v\n", err)
		return 1
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pubHex := hex.EncodeToString(priv.Public().(ed25519.PublicKey))
	privateText := base64.StdEncoding.EncodeToString(seed) + "\n"
	for i := range seed {
		seed[i] = 0
	}
	if !*force {
		if _, err := os.Stat(*privateOut); err == nil {
			fmt.Fprintf(stderr, "error: %s already exists; refusing to overwrite without -force\n", *privateOut)
			return 1
		} else if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stderr, "error: inspect %s: %v\n", *privateOut, err)
			return 1
		}
	}
	if err := os.MkdirAll(filepath.Dir(*privateOut), 0o700); err != nil {
		fmt.Fprintf(stderr, "error: create key directory: %v\n", err)
		return 1
	}
	if err := writeFileAtomic(*privateOut, []byte(privateText), 0o600); err != nil {
		fmt.Fprintf(stderr, "error: write private key file: %v\n", err)
		return 1
	}
	res := keygenResult{PublicKeyHex: pubHex, PrivateKeyFile: *privateOut}
	if *jsonOut {
		raw, _ := json.MarshalIndent(res, "", "  ")
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fmt.Fprintf(stdout, "public_key_hex: %s\nprivate_key_file: %s\n", pubHex, *privateOut)
	fmt.Fprintln(stdout, "note: keep the private key file secret; it is never printed. Store it only in ignored .tools/keys/ and the GitHub Actions secret.")
	return 0
}

func loadSigningKey(keyFile, keyEnv string, getenv func(string) string) (ed25519.PrivateKey, string, error) {
	if keyFile != "" {
		data, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, "", fmt.Errorf("read key file %q: %v", keyFile, err)
		}
		priv, err := extmanifest.ParseSigningSeedBase64(string(data))
		if err != nil {
			return nil, "", fmt.Errorf("key file %q: %w", keyFile, err)
		}
		return priv, "file:" + keyFile, nil
	}
	if keyEnv == "" {
		keyEnv = defaultKeyEnv
	}
	val := getenv(keyEnv)
	if strings.TrimSpace(val) == "" {
		return nil, "", fmt.Errorf("signing key environment variable %s is empty (GitHub Actions secret not configured?)", keyEnv)
	}
	priv, err := extmanifest.ParseSigningSeedBase64(val)
	if err != nil {
		return nil, "", fmt.Errorf("signing key from environment variable %s: %w", keyEnv, err)
	}
	return priv, "env:" + keyEnv, nil
}

// decodeManifestInput 读取 -in：已签名信封（必须能用当前签名密钥对应的公钥验签）或纯 payload Manifest JSON。
func decodeManifestInput(raw []byte, pub ed25519.PublicKey) (*extmanifest.Manifest, bool, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, false, fmt.Errorf("input manifest is not valid JSON: %v", err)
	}
	_, hasPayload := probe["payload"]
	_, hasSignature := probe["signature"]
	_, hasAlgorithm := probe["algorithm"]
	if hasPayload || hasSignature || hasAlgorithm {
		verified, err := extmanifest.Verify(pub, raw)
		if err != nil {
			return nil, true, fmt.Errorf("existing signed manifest failed verification with the signing key: %w", err)
		}
		m := verified.Manifest
		return &m, true, nil
	}
	var m extmanifest.Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, false, fmt.Errorf("input is neither a signed manifest envelope nor a manifest payload: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false, fmt.Errorf("input manifest payload has trailing data")
	}
	return &m, false, nil
}

type signResult struct {
	SignedManifest string `json:"signed_manifest"`
	ExtensionID    string `json:"extension_id"`
	Version        string `json:"extension_version"`
	ReleaseTag     string `json:"release_tag"`
	AssetName      string `json:"asset_name"`
	DownloadURL    string `json:"download_url"`
	Size           int64  `json:"size"`
	SHA256         string `json:"sha256"`
	GeneratedAt    int64  `json:"generated_at"`
	AssetVerified  bool   `json:"asset_verified"`
	KeySource      string `json:"key_source"`
}

func splitPlatforms(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func runSign(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	fs.SetOutput(stderr)
	inPath := fs.String("in", "", "input manifest file: signed envelope or plain payload JSON (optional when -create creates a new manifest)")
	outPath := fs.String("out", "", "output signed manifest file (required)")
	keyFile := fs.String("key-file", "", "file containing base64 Ed25519 seed/private key (never printed)")
	keyEnv := fs.String("key-env", defaultKeyEnv, "environment variable name containing the base64 Ed25519 seed/private key")
	id := fs.String("id", extmanifest.ExtensionIDVirtualLAN, "extension id to update")
	assetPath := fs.String("asset", "", "extension zip file: sets size and sha256 of the entry")
	version := fs.String("version", "", "override extension version (semver)")
	releaseTag := fs.String("release-tag", "", "override release_tag")
	assetName := fs.String("asset-name", "", "override asset_name (*.zip)")
	minClient := fs.String("min-client-version", "", "override min_client_version")
	minServer := fs.String("min-server-version", "", "override min_server_version")
	platforms := fs.String("platforms", "", "override platforms (comma-separated; v0.2.5 only windows)")
	name := fs.String("name", "", "override display name")
	description := fs.String("description", "", "override description")
	generatedAt := fs.Int64("generated-at", 0, "override generated_at (Unix seconds; 0 = current time)")
	create := fs.Bool("create", false, "allow creating a new manifest/entry when -in is missing or the extension id is absent")
	jsonOut := fs.Bool("json", false, "print result as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "error: unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if strings.TrimSpace(*outPath) == "" {
		fmt.Fprintln(stderr, "error: -out is required")
		return 2
	}
	if *id == "" {
		fmt.Fprintln(stderr, "error: -id must not be empty")
		return 2
	}
	priv, keySource, err := loadSigningKey(*keyFile, *keyEnv, getenv)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	pub := priv.Public().(ed25519.PublicKey)

	var m *extmanifest.Manifest
	now := time.Now().Unix()
	fromEnvelope := false
	newManifest := false
	if *inPath == "" {
		if !*create {
			fmt.Fprintln(stderr, "error: -in is required unless -create is given")
			return 2
		}
		m = &extmanifest.Manifest{Schema: extmanifest.PayloadSchema, GeneratedAt: now, Extensions: []extmanifest.Extension{}}
		newManifest = true
	} else {
		raw, rerr := os.ReadFile(*inPath)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) && *create {
				m = &extmanifest.Manifest{Schema: extmanifest.PayloadSchema, GeneratedAt: now, Extensions: []extmanifest.Extension{}}
				newManifest = true
			} else {
				fmt.Fprintf(stderr, "error: read input manifest %s: %v\n", *inPath, rerr)
				return 1
			}
		} else {
			loaded, isEnvelope, derr := decodeManifestInput(raw, pub)
			if derr != nil {
				fmt.Fprintf(stderr, "error: %v\n", derr)
				return 1
			}
			m = loaded
			fromEnvelope = isEnvelope
			if !isEnvelope && *create {
				// 纯 payload 输入：保留调用方给出的 schema（若缺失则视为新建）。
				if m.Schema == 0 {
					m.Schema = extmanifest.PayloadSchema
				}
			}
		}
	}
	if m.Extensions == nil {
		m.Extensions = []extmanifest.Extension{}
	}
	if *generatedAt > 0 {
		m.GeneratedAt = *generatedAt
	} else if fromEnvelope || newManifest {
		// 已签名信封重签（发布/更新）总是刷新 generated_at；纯 payload 输入保持其值以便复现测试向量。
		m.GeneratedAt = now
	} else if m.GeneratedAt <= 0 {
		m.GeneratedAt = now
	}

	idx := -1
	for i := range m.Extensions {
		if m.Extensions[i].ID == *id {
			idx = i
			break
		}
	}
	if idx < 0 {
		if !*create {
			fmt.Fprintf(stderr, "error: extension %q not found in manifest; use -create to add it\n", *id)
			return 1
		}
		entry := extmanifest.Extension{ID: *id, Platforms: []string{extmanifest.PlatformWindows}}
		if *id == extmanifest.ExtensionIDVirtualLAN {
			entry.Name = "虚拟局域网"
			entry.Description = "通过 Game Link 组起 IPv4 虚拟局域网"
			entry.Version = extmanifest.ExtensionVersionVirtualLAN
			entry.ReleaseTag = extmanifest.VLANReleaseTag
			entry.AssetName = extmanifest.VLANAssetName
		}
		m.Extensions = append(m.Extensions, entry)
		idx = len(m.Extensions) - 1
	}
	e := &m.Extensions[idx]
	if *name != "" {
		e.Name = *name
	}
	if *description != "" {
		e.Description = *description
	}
	if *version != "" {
		e.Version = *version
	}
	if *releaseTag != "" {
		e.ReleaseTag = *releaseTag
	}
	if *assetName != "" {
		e.AssetName = *assetName
	}
	if *minClient != "" {
		e.MinClientVersion = *minClient
	}
	if *minServer != "" {
		e.MinServerVersion = *minServer
	}
	if *platforms != "" {
		e.Platforms = splitPlatforms(*platforms)
	}
	e.DownloadURL = extmanifest.DownloadURLFor(e.ReleaseTag, e.AssetName)

	var assetBytes []byte
	if *assetPath != "" {
		data, rerr := os.ReadFile(*assetPath)
		if rerr != nil {
			fmt.Fprintf(stderr, "error: read asset %s: %v\n", *assetPath, rerr)
			return 1
		}
		if len(data) == 0 || len(data) > extmanifest.MaxExtensionPackageSize {
			fmt.Fprintf(stderr, "error: asset size %d out of range [1, %d]\n", len(data), extmanifest.MaxExtensionPackageSize)
			return 1
		}
		sum := sha256.Sum256(data)
		e.Size = int64(len(data))
		e.SHA256 = hex.EncodeToString(sum[:])
		assetBytes = data
	}
	signedRaw, err := extmanifest.BuildSignedEnvelope(priv, m)
	if err != nil {
		fmt.Fprintf(stderr, "error: build signed manifest: %v\n", err)
		return 1
	}
	verified, err := extmanifest.Verify(pub, signedRaw)
	if err != nil {
		fmt.Fprintf(stderr, "error: self-verify signed manifest: %v\n", err)
		return 1
	}
	signedEntry, ok := verified.Extension(*id)
	if !ok {
		fmt.Fprintf(stderr, "error: signed manifest missing extension %q\n", *id)
		return 1
	}
	assetVerified := false
	if assetBytes != nil {
		if err := signedEntry.VerifyPackage(assetBytes); err != nil {
			fmt.Fprintf(stderr, "error: verify package hash/size: %v\n", err)
			return 1
		}
		if signedEntry.ID == extmanifest.ExtensionIDVirtualLAN && signedEntry.Version == extmanifest.ExtensionVersionVirtualLAN {
			if _, err := extmanifest.VerifyVLANPackage(assetBytes, signedEntry); err != nil {
				fmt.Fprintf(stderr, "error: verify package structure/metadata: %v\n", err)
				return 1
			}
		}
		assetVerified = true
	}
	if err := writeFileAtomic(*outPath, signedRaw, 0o644); err != nil {
		fmt.Fprintf(stderr, "error: write signed manifest %s: %v\n", *outPath, err)
		return 1
	}
	res := signResult{
		SignedManifest: *outPath, ExtensionID: signedEntry.ID, Version: signedEntry.Version,
		ReleaseTag: signedEntry.ReleaseTag, AssetName: signedEntry.AssetName, DownloadURL: signedEntry.DownloadURL,
		Size: signedEntry.Size, SHA256: signedEntry.SHA256, GeneratedAt: verified.Manifest.GeneratedAt,
		AssetVerified: assetVerified, KeySource: keySource,
	}
	if *jsonOut {
		raw, _ := json.MarshalIndent(res, "", "  ")
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fmt.Fprintf(stdout, "signed_manifest: %s\n", res.SignedManifest)
	fmt.Fprintf(stdout, "key_source: %s\n", res.KeySource)
	fmt.Fprintf(stdout, "extension_id: %s\n", res.ExtensionID)
	fmt.Fprintf(stdout, "extension_version: %s\n", res.Version)
	fmt.Fprintf(stdout, "release_tag: %s\n", res.ReleaseTag)
	fmt.Fprintf(stdout, "asset_name: %s\n", res.AssetName)
	fmt.Fprintf(stdout, "download_url: %s\n", res.DownloadURL)
	fmt.Fprintf(stdout, "size: %d\n", res.Size)
	fmt.Fprintf(stdout, "sha256: %s\n", res.SHA256)
	fmt.Fprintf(stdout, "generated_at: %d\n", res.GeneratedAt)
	fmt.Fprintf(stdout, "asset_verified: %t\n", res.AssetVerified)
	return 0
}

type verifyResult struct {
	ManifestOK           bool   `json:"manifest_ok"`
	GeneratedAt          int64  `json:"generated_at"`
	ExtensionID          string `json:"extension_id"`
	ExtensionVersion     string `json:"extension_version"`
	ReleaseTag           string `json:"release_tag"`
	AssetName            string `json:"asset_name"`
	DownloadURL          string `json:"download_url"`
	Size                 int64  `json:"size"`
	SHA256               string `json:"sha256"`
	MinClientVersion     string `json:"min_client_version"`
	MinServerVersion     string `json:"min_server_version"`
	AssetVerified        bool   `json:"asset_verified"`
	PackageLayoutChecked bool   `json:"package_layout_checked"`
}

func runVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	inPath := fs.String("in", "", "signed manifest envelope file (required)")
	pubHex := fs.String("pubkey-hex", "", "optional Ed25519 public key hex override (default: embedded OfficialPublicKeyHex)")
	assetPath := fs.String("asset", "", "optional extension zip to verify against the signed entry")
	id := fs.String("id", extmanifest.ExtensionIDVirtualLAN, "extension id to inspect/verify")
	jsonOut := fs.Bool("json", false, "print result as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "error: unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if strings.TrimSpace(*inPath) == "" {
		fmt.Fprintln(stderr, "error: -in is required")
		return 2
	}
	raw, err := os.ReadFile(*inPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: read manifest %s: %v\n", *inPath, err)
		return 1
	}
	var pub ed25519.PublicKey
	if *pubHex != "" {
		pub, err = extmanifest.ParsePublicKeyHex(*pubHex)
	} else {
		pub, err = extmanifest.OfficialPublicKey()
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: public key: %v\n", err)
		return 1
	}
	verified, err := extmanifest.Verify(pub, raw)
	if err != nil {
		fmt.Fprintf(stderr, "error: verify manifest: %v\n", err)
		return 1
	}
	entry, ok := verified.Extension(*id)
	if !ok {
		fmt.Fprintf(stderr, "error: manifest does not contain extension %q\n", *id)
		return 1
	}
	res := verifyResult{
		ManifestOK: true, GeneratedAt: verified.Manifest.GeneratedAt,
		ExtensionID: entry.ID, ExtensionVersion: entry.Version, ReleaseTag: entry.ReleaseTag,
		AssetName: entry.AssetName, DownloadURL: entry.DownloadURL, Size: entry.Size, SHA256: entry.SHA256,
		MinClientVersion: entry.MinClientVersion, MinServerVersion: entry.MinServerVersion,
	}
	if *assetPath != "" {
		data, rerr := os.ReadFile(*assetPath)
		if rerr != nil {
			fmt.Fprintf(stderr, "error: read asset %s: %v\n", *assetPath, rerr)
			return 1
		}
		if err := entry.VerifyPackage(data); err != nil {
			fmt.Fprintf(stderr, "error: verify package: %v\n", err)
			return 1
		}
		res.AssetVerified = true
		if entry.ID == extmanifest.ExtensionIDVirtualLAN && entry.Version == extmanifest.ExtensionVersionVirtualLAN {
			if _, err := extmanifest.VerifyVLANPackage(data, entry); err != nil {
				fmt.Fprintf(stderr, "error: verify package structure/metadata: %v\n", err)
				return 1
			}
			res.PackageLayoutChecked = true
		}
	}
	if *jsonOut {
		rawOut, _ := json.MarshalIndent(res, "", "  ")
		fmt.Fprintln(stdout, string(rawOut))
		return 0
	}
	fmt.Fprintf(stdout, "manifest_ok: true\n")
	fmt.Fprintf(stdout, "generated_at: %d\n", res.GeneratedAt)
	fmt.Fprintf(stdout, "extension_id: %s\n", res.ExtensionID)
	fmt.Fprintf(stdout, "extension_version: %s\n", res.ExtensionVersion)
	fmt.Fprintf(stdout, "release_tag: %s\n", res.ReleaseTag)
	fmt.Fprintf(stdout, "asset_name: %s\n", res.AssetName)
	fmt.Fprintf(stdout, "download_url: %s\n", res.DownloadURL)
	fmt.Fprintf(stdout, "size: %d\n", res.Size)
	fmt.Fprintf(stdout, "sha256: %s\n", res.SHA256)
	fmt.Fprintf(stdout, "min_client_version: %s\n", res.MinClientVersion)
	fmt.Fprintf(stdout, "min_server_version: %s\n", res.MinServerVersion)
	if *assetPath != "" {
		fmt.Fprintf(stdout, "asset_verified: %t\n", res.AssetVerified)
		fmt.Fprintf(stdout, "package_layout_checked: %t\n", res.PackageLayoutChecked)
	}
	return 0
}
