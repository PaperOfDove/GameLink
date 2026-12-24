//go:build windows

package client

import (
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// Windows 下敏感字段（建房密钥、自己的邀请密钥明文、设备种子）只经 DPAPI 加密落盘：
// CryptProtectData 使用当前用户作用域（CRYPTPROTECT_UI_FORBIDDEN，不弹 UI），
// 并附加固定的应用级 entropy，使密文难以被其他程序直接解密后滥用。
// 密文文件 secrets.dat = ASCII("GLDPAPI2") || DPAPI blob（v2 与新 entropy 绑定；旧 v1 密文不兼容）。
const (
	dpapiMagic              = "GLDPAPI2"
	cryptProtectUIForbidden = 0x1
)

var secretEntropy = []byte("game-link/v2/client-secrets")

type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	modCrypt32             = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = modCrypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = modCrypt32.NewProc("CryptUnprotectData")
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree          = modKernel32.NewProc("LocalFree")
)

func dpapiCrypt(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New("empty input")
	}
	inBlob := dataBlob{cbData: uint32(len(in)), pbData: &in[0]}
	entBlob := dataBlob{cbData: uint32(len(secretEntropy)), pbData: &secretEntropy[0]}
	var out dataBlob
	r1, _, callErr := proc.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0, // ppszDataDescr / name: 不需要描述
		uintptr(unsafe.Pointer(&entBlob)),
		0, // reserved
		0, // prompt struct: 不弹 UI
		uintptr(cryptProtectUIForbidden),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(in)
	runtime.KeepAlive(secretEntropy)
	if r1 == 0 {
		return nil, fmt.Errorf("DPAPI call failed: %v", callErr)
	}
	if out.pbData == nil || out.cbData == 0 {
		return nil, errors.New("DPAPI returned empty result")
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	src := unsafe.Slice(out.pbData, int(out.cbData))
	res := make([]byte, len(src))
	copy(res, src)
	return res, nil
}

type dpapiCodec struct{}

func (dpapiCodec) Name() string     { return "dpapi" }
func (dpapiCodec) FileName() string { return "secrets.dat" }

func (dpapiCodec) Encrypt(plain []byte) ([]byte, error) {
	blob, err := dpapiCrypt(procCryptProtectData, plain)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(dpapiMagic)+len(blob))
	out = append(out, dpapiMagic...)
	out = append(out, blob...)
	return out, nil
}

func (dpapiCodec) Decrypt(blob []byte) ([]byte, error) {
	if !bytes.HasPrefix(blob, []byte(dpapiMagic)) {
		return nil, errors.New("unrecognized secret store format (expected gamelink/2 DPAPI blob)")
	}
	return dpapiCrypt(procCryptUnprotectData, blob[len(dpapiMagic):])
}

func platformSecretCodec() (secretCodec, error) {
	return dpapiCodec{}, nil
}
