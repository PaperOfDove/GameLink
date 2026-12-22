//go:build !windows

package client

import (
	"bytes"
	"errors"
)

// 非 Windows 平台没有 DPAPI：仅提供带 0600 权限的文件回退，供自动化测试使用。
// 它不是生产级密钥保护（任何能读取该文件的用户/进程都可读取明文），
// 生产 Windows 客户端一律走 secret_windows.go 的 DPAPI 实现。
const fileFallbackMagic = "GLFILE1\n"

type fileFallbackCodec struct{}

func (fileFallbackCodec) Name() string     { return "file-test-fallback" }
func (fileFallbackCodec) FileName() string { return "secrets.json" }

func (fileFallbackCodec) Encrypt(plain []byte) ([]byte, error) {
	out := make([]byte, 0, len(fileFallbackMagic)+len(plain))
	out = append(out, fileFallbackMagic...)
	out = append(out, plain...)
	return out, nil
}

func (fileFallbackCodec) Decrypt(blob []byte) ([]byte, error) {
	if !bytes.HasPrefix(blob, []byte(fileFallbackMagic)) {
		return nil, errors.New("unrecognized secret store format")
	}
	out := make([]byte, len(blob)-len(fileFallbackMagic))
	copy(out, blob[len(fileFallbackMagic):])
	return out, nil
}

func platformSecretCodec() (secretCodec, error) {
	return fileFallbackCodec{}, nil
}
