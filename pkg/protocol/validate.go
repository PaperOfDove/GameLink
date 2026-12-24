package protocol

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidTunnel 表示隧道声明/参数校验失败。
var ErrInvalidTunnel = errors.New("protocol: invalid tunnel")

// ValidName 校验网络名/隧道名/设备名：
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

// ValidateTunnelParams 校验隧道的可编辑参数：ServiceID 非零、名称合法、协议为 tcp/udp、
// local_port 与 external_port 均在 1..65535。失败时返回包装 ErrInvalidTunnel 的错误。
func ValidateTunnelParams(serviceID ServiceID, name, protocol string, localPort, externalPort int) error {
	if serviceID.IsZero() {
		return fmt.Errorf("%w: service_id is zero", ErrInvalidTunnel)
	}
	if !ValidName(name) {
		return fmt.Errorf("%w: invalid tunnel name", ErrInvalidTunnel)
	}
	if !ValidProtocol(protocol) {
		return fmt.Errorf("%w: protocol must be %q or %q", ErrInvalidTunnel, ProtocolTCP, ProtocolUDP)
	}
	if !ValidPort(localPort) {
		return fmt.Errorf("%w: local_port %d out of range", ErrInvalidTunnel, localPort)
	}
	if !ValidPort(externalPort) {
		return fmt.Errorf("%w: external_port %d out of range", ErrInvalidTunnel, externalPort)
	}
	return nil
}

// ValidateParams 校验隧道的可编辑参数（身份、所有权、状态字段不在此校验）。
func (t Tunnel) ValidateParams() error {
	return ValidateTunnelParams(t.ServiceID, t.Name, t.Protocol, t.LocalPort, t.ExternalPort)
}
