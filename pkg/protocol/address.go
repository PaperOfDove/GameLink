package protocol

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// 地址与回环映射边界。
const (
	// DefaultServerPort 是用户未填写端口时的默认 QUIC 端口。
	DefaultServerPort = 443
	// MaxServerAddressBytes 是服务器地址（host:port）的最大长度，与邀请码 u8 长度字段一致。
	MaxServerAddressBytes = 255
)

// ErrInvalidServerAddress 表示服务器地址不是合法的 host:port。
var ErrInvalidServerAddress = errors.New("protocol: invalid server address")

func validateHost(host string) error {
	if host == "" {
		return fmt.Errorf("%w: empty host", ErrInvalidServerAddress)
	}
	if len(host) > 253 {
		return fmt.Errorf("%w: host too long", ErrInvalidServerAddress)
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		if c <= 0x20 || c >= 0x7f {
			return fmt.Errorf("%w: host contains whitespace, control or non-ASCII byte", ErrInvalidServerAddress)
		}
		if strings.IndexByte("/\\?#@[]%", c) >= 0 {
			return fmt.Errorf("%w: host contains forbidden character %q", ErrInvalidServerAddress, c)
		}
	}
	return nil
}

func parsePort(portStr string) (int, error) {
	if portStr == "" {
		return 0, fmt.Errorf("%w: empty port", ErrInvalidServerAddress)
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return 0, fmt.Errorf("%w: port must be numeric", ErrInvalidServerAddress)
		}
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("%w: port out of range", ErrInvalidServerAddress)
	}
	return p, nil
}

// validateBracketedHost 要求方括号形式的主机必须是纯 IPv6 字面量（不接受 [hostname] 或带 zone 的地址）。
func validateBracketedHost(raw, host string) error {
	if !strings.HasPrefix(raw, "[") {
		return nil
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is6() || addr.Zone() != "" {
		return fmt.Errorf("%w: bracketed host must be a plain IPv6 literal", ErrInvalidServerAddress)
	}
	return nil
}

// ValidateServerAddress 严格校验 "host:port"（host 可为域名、IPv4 或方括号 IPv6；port 为 1-65535 数字）。
func ValidateServerAddress(addr string) error {
	if len(addr) == 0 || len(addr) > MaxServerAddressBytes {
		return fmt.Errorf("%w: length must be 1..%d bytes", ErrInvalidServerAddress, MaxServerAddressBytes)
	}
	if !isASCIIPrintable(addr) {
		return fmt.Errorf("%w: contains whitespace, control or non-ASCII bytes", ErrInvalidServerAddress)
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidServerAddress, err)
	}
	if err := validateHost(host); err != nil {
		return err
	}
	if err := validateBracketedHost(addr, host); err != nil {
		return err
	}
	if _, err := parsePort(portStr); err != nil {
		return err
	}
	return nil
}

func isASCIIPrintable(s string) bool {
	for _, r := range s {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

// NormalizeServerAddress 规范化用户输入的服务器地址，返回 "host:port"：
//   - 已含端口：校验端口后输出规范形式（去掉端口前导零）；
//   - 不含端口：补 defaultPort（0 则用 443）；裸 IPv6 地址自动加方括号；
//   - "host:非数字端口" 或空串等非法输入返回错误。
func NormalizeServerAddress(raw string, defaultPort int) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: empty address", ErrInvalidServerAddress)
	}
	if defaultPort == 0 {
		defaultPort = DefaultServerPort
	}
	if defaultPort < 1 || defaultPort > 65535 {
		return "", fmt.Errorf("%w: default port out of range", ErrInvalidServerAddress)
	}
	if host, portStr, err := net.SplitHostPort(raw); err == nil {
		port, perr := parsePort(portStr)
		if perr != nil {
			return "", perr
		}
		if err := validateHost(host); err != nil {
			return "", err
		}
		if err := validateBracketedHost(raw, host); err != nil {
			return "", err
		}
		out := net.JoinHostPort(host, strconv.Itoa(port))
		if len(out) > MaxServerAddressBytes {
			return "", fmt.Errorf("%w: address too long", ErrInvalidServerAddress)
		}
		return out, nil
	}
	// 未带端口。若恰好一个冒号，说明是 "host:非法端口"，不是裸主机名。
	if strings.Count(raw, ":") == 1 {
		return "", fmt.Errorf("%w: invalid host:port %q", ErrInvalidServerAddress, raw)
	}
	host := raw
	bracketed := false
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		bracketed = true
		host = host[1 : len(host)-1]
	}
	if strings.Contains(host, ":") {
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", fmt.Errorf("%w: invalid IPv6 host %q", ErrInvalidServerAddress, host)
		}
	} else if bracketed {
		return "", fmt.Errorf("%w: bracketed host must be a plain IPv6 literal", ErrInvalidServerAddress)
	}
	if err := validateHost(host); err != nil {
		return "", err
	}
	out := net.JoinHostPort(host, strconv.Itoa(defaultPort))
	if len(out) > MaxServerAddressBytes {
		return "", fmt.Errorf("%w: address too long", ErrInvalidServerAddress)
	}
	return out, nil
}

// IsMappingIP 报告 ip 是否属于 Game Link 成员回环映射网段 127.77.0.0/16（IPv4）。
// 客户端只允许在该网段上为导入的网络监听映射端口。
func IsMappingIP(ip netip.Addr) bool {
	if !ip.Is4() {
		return false
	}
	a := ip.As4()
	return a[0] == 127 && a[1] == 77
}

// IsMappingIPString 是 IsMappingIP 的字符串版本。
func IsMappingIPString(s string) bool {
	ip, err := netip.ParseAddr(strings.TrimSpace(s))
	return err == nil && ip.Is4() && IsMappingIP(ip)
}

// IsLocalTargetIP 报告 ip 是否为房主唯一允许连接的本机目标 127.0.0.1。
func IsLocalTargetIP(ip netip.Addr) bool {
	if !ip.Is4() {
		return false
	}
	return ip.As4() == [4]byte{127, 0, 0, 1}
}
