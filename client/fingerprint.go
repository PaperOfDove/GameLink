package client

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/game-link/game-link/pkg/protocol"
)

// 设备指纹分量标签（规范化后带分量名前缀参与 HashDeviceFingerprint，避免拼接歧义）。
// 这些常量只描述分量类别；原始分量值仅在采集函数局部变量中存在，绝不写入配置/日志/网络。
const (
	fpLabelMachineGUID  = "windows/machine-guid:"
	fpLabelSMBIOSUUID   = "windows/smbios-uuid:"
	fpLabelVolumeSerial = "windows/system-volume-serial:"
	fpLabelNonWindows   = "gamelink-test/nonwindows-fallback:"
)

// testFingerprintParts 返回 Windows 采集分量规范化后、添加标签的结果（供哈希与单元测试）。
// 规则（文档化）：
//   - MachineGuid 可读且非占位 → 作为首要分量；
//   - SMBIOS/主板 UUID 可读、非全零/全 FF/已知占位字符串 → 作为第二分量（与 MachineGuid 共同参与）；
//   - 两者都不可读时才回退系统卷序列号；全部不可得 → 错误（不生成易变指纹）。
//
// 原始分量不离开本函数/调用栈；调用方只保存最终哈希。
func windowsFingerprintParts(machineGUID, smbiosUUID, volumeSerial string) ([]string, error) {
	parts := make([]string, 0, 2)
	if mg := normalizeMachineGUID(machineGUID); mg != "" {
		parts = append(parts, fpLabelMachineGUID+mg)
	}
	if su := normalizeSMBIOSUUID(smbiosUUID); su != "" {
		parts = append(parts, fpLabelSMBIOSUUID+su)
	}
	if len(parts) == 0 {
		if vs := normalizeVolumeSerial(volumeSerial); vs != "" {
			parts = append(parts, fpLabelVolumeSerial+vs)
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("client: no stable device identifiers available")
	}
	return parts, nil
}

// windowsFingerprintHash 计算 Windows 分量的设备指纹哈希（不返回原始分量）。
func windowsFingerprintHash(machineGUID, smbiosUUID, volumeSerial string) (protocol.DeviceFingerprintHash, error) {
	parts, err := windowsFingerprintParts(machineGUID, smbiosUUID, volumeSerial)
	if err != nil {
		return protocol.DeviceFingerprintHash{}, err
	}
	return protocol.HashDeviceFingerprint(parts...), nil
}

// normalizeMachineGUID 规范化 Windows MachineGuid：去空白、转小写、只接受可打印 ASCII 标识（≤128）。
func normalizeMachineGUID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || len(s) > 128 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x20 || c >= 0x7f {
			return ""
		}
	}
	// 全零占位（异常镜像）不参与。
	if strings.Trim(s, "0-") == "" {
		return ""
	}
	return s
}

// normalizeVolumeSerial 规范化系统卷序列号：仅接受 1..16 位小写十六进制（去前导 0 后的 8 位 DWORD 形式，如 "1a2b3c4d"）。
func normalizeVolumeSerial(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || len(s) > 16 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return ""
		}
	}
	if strings.Trim(s, "0") == "" {
		return ""
	}
	return s
}

// smbiosPlaceholderValues 是固件/虚拟机常见的无意义 UUID 文本（小写比较）。
var smbiosPlaceholderValues = map[string]struct{}{
	"not settable":                         {},
	"not present":                          {},
	"not available":                        {},
	"default string":                       {},
	"to be filled by o.e.m.":               {},
	"to be filled by oem":                  {},
	"system serial number":                 {},
	"none":                                 {},
	"unknown":                              {},
	"n/a":                                  {},
	"na":                                   {},
	"00000000-0000-0000-0000-000000000000": {},
	"ffffffff-ffff-ffff-ffff-ffffffffffff": {},
}

// normalizeSMBIOSUUID 规范化 SMBIOS UUID 文本为 8-4-4-4-12 小写形式；占位/非法返回空串。
func normalizeSMBIOSUUID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || len(s) > 64 {
		return ""
	}
	if _, placeholder := smbiosPlaceholderValues[s]; placeholder {
		return ""
	}
	// 去掉常见分隔与可选 0x 前缀，统一为 32 位 hex。
	s = strings.TrimPrefix(s, "0x")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '-' || c == ':' || c == ' ' || c == '{' || c == '}' {
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return ""
		}
		b.WriteByte(c)
	}
	h := b.String()
	if len(h) != 32 {
		return ""
	}
	// 全零/全 FF 无效。
	if strings.Trim(h, "0") == "" || strings.Trim(h, "f") == "" {
		return ""
	}
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// formatSMBIOSUUID 把 SMBIOS Type 1 的 16 字节 UUID 转为规范文本（前 3 字段 little-endian，后 2 字段 big-endian）。
func formatSMBIOSUUID(b []byte) string {
	if len(b) != 16 {
		return ""
	}
	// 转成混合字节序的 32 位/16 位 hex 串：time_low(LE4) time_mid(LE2) time_hi(LE2) clock_seq(BE2) node(BE6)。
	out := make([]byte, 32)
	hex.Encode(out[0:8], reverseBytes(b[0:4]))
	hex.Encode(out[8:12], reverseBytes(b[4:6]))
	hex.Encode(out[12:16], reverseBytes(b[6:8]))
	hex.Encode(out[16:20], b[8:10])
	hex.Encode(out[20:32], b[10:16])
	return normalizeSMBIOSUUID(string(out))
}

func reverseBytes(in []byte) []byte {
	out := make([]byte, len(in))
	for i := range in {
		out[len(in)-1-i] = in[i]
	}
	return out
}

// parseSMBIOSUUID 从 GetSystemFirmwareTable('RSMB', 0) 返回的原始缓冲区解析 Type 1（System Information）UUID。
// 缓冲区布局：'RawSMBIOSData' 头 8 字节（偏移 4..8 为结构表长度，小端 uint32），随后是 SMBIOS 结构表。
// 解析失败/无 Type 1/UUID 为占位时返回空串（调用方按分量缺失处理）。
func parseSMBIOSUUID(buf []byte) string {
	if len(buf) < 8 {
		return ""
	}
	used := int(binary.LittleEndian.Uint32(buf[4:8]))
	data := buf[8:]
	if used > 0 && used <= len(data) {
		data = data[:used]
	}
	i := 0
	for i+4 <= len(data) {
		typ := data[i]
		length := int(data[i+1])
		if length < 4 {
			return ""
		}
		formattedEnd := i + length
		if formattedEnd > len(data) {
			return ""
		}
		if typ == 1 && length >= 0x19 {
			return formatSMBIOSUUID(data[i+8 : i+24])
		}
		// 跳过字符串集：连续两个 NUL 结束（第一个结束最后一条字符串，第二个结束字符串集）。
		if typ == 127 { // End-of-table
			return ""
		}
		j := formattedEnd
		for j < len(data) {
			if data[j] == 0 {
				j++
				if j < len(data) && data[j] == 0 {
					j++
					break
				}
				continue
			}
			j++
		}
		i = j
	}
	return ""
}

// sanitizeDeviceName 清洗自动采集的设备名，保证满足 protocol.ValidName（非空、≤96 字节、无首尾空白/控制字符）。
// 不合法时去掉控制字符并按 UTF-8 边界截断到 96 字节；仍不合法则返回空串（调用方回退 Windows-PC-xxxx）。
func sanitizeDeviceName(raw string) string {
	if !utf8.ValidString(raw) {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return ""
	}
	const maxBytes = protocol.MaxNameBytes
	if len(s) > maxBytes {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = strings.TrimSpace(s[:cut])
	}
	if !protocol.ValidName(s) {
		return ""
	}
	return s
}

// fallbackDeviceName 生成 Windows-PC-xxxx 形式的回退设备名（xxxx 为 4 位小写十六进制随机数）。
func fallbackDeviceName() string {
	return "Windows-PC-" + randomHexSuffix(4)
}
