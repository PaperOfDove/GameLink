package protocol

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidService 表示服务声明校验失败。
var ErrInvalidService = errors.New("protocol: invalid service")

// ValidName 校验房间名/服务名/设备名：
// 非空、合法 UTF-8、不超过 MaxNameBytes 字节、无首尾空白、不含控制字符。
func ValidName(s string) bool {
	if s == "" || len(s) > MaxNameBytes || !utf8.ValidString(s) {
		return false
	}
	if strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ValidProtocol 报告协议标识是否为 "tcp" 或 "udp"。
func ValidProtocol(p string) bool { return p == ProtocolTCP || p == ProtocolUDP }

// ValidPort 报告端口是否在 1..65535。
func ValidPort(p int) bool { return p >= 1 && p <= 65535 }

// Validate 校验服务声明：ServiceID 非零、名称合法、协议为 tcp/udp、两个端口均在 1..65535。
func (s Service) Validate() error {
	if s.ServiceID.IsZero() {
		return fmt.Errorf("%w: service_id is zero", ErrInvalidService)
	}
	if !ValidName(s.Name) {
		return fmt.Errorf("%w: invalid service name", ErrInvalidService)
	}
	if !ValidProtocol(s.Protocol) {
		return fmt.Errorf("%w: protocol must be %q or %q", ErrInvalidService, ProtocolTCP, ProtocolUDP)
	}
	if !ValidPort(s.LocalPort) {
		return fmt.Errorf("%w: local_port %d out of range", ErrInvalidService, s.LocalPort)
	}
	if !ValidPort(s.ExternalPort) {
		return fmt.Errorf("%w: external_port %d out of range", ErrInvalidService, s.ExternalPort)
	}
	return nil
}
