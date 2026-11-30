// Package netutil provides offline network-engineering utilities: IPv4/IPv6
// subnet and wildcard mask calculations, MAC address normalization across
// vendor notations, and built-in IEEE OUI vendor lookup.
package netutil

import (
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"strings"
)

// SubnetInfo holds the computed properties of an IPv4 or IPv6 subnet.
type SubnetInfo struct {
	Prefix      netip.Prefix
	InputAddr   netip.Addr
	Network     string
	Netmask     string
	Wildcard    string
	Broadcast   string
	FirstHost   string
	LastHost    string
	UsableHosts string
	Scope       string
}

var (
	errInvalidSubnet = errors.New("netutil: invalid IP, CIDR, netmask, or wildcard")
	errInvalidMAC    = errors.New("netutil: invalid MAC address")
)

// ParseSubnet parses an IPv4/IPv6 CIDR ("10.12.34.5/23", "2001:db8::1/64"),
// bare IP ("192.168.1.1"), or IPv4 + netmask/wildcard ("10.12.34.0 255.255.254.0",
// "10.12.34.0 0.0.1.255", "10.12.34.0/0.0.1.255").
func ParseSubnet(input string) (SubnetInfo, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return SubnetInfo{}, errInvalidSubnet
	}

	if prefix, err := netip.ParsePrefix(trimmed); err == nil {
		return buildSubnetInfo(prefix), nil
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		bits := 32
		if addr.Is6() {
			bits = 128
		}
		return buildSubnetInfo(netip.PrefixFrom(addr, bits)), nil
	}

	parts := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '/'
	})
	if len(parts) != 2 {
		return SubnetInfo{}, errInvalidSubnet
	}
	addr, err := netip.ParseAddr(parts[0])
	if err != nil || !addr.Is4() {
		return SubnetInfo{}, errInvalidSubnet
	}
	maskAddr, err := netip.ParseAddr(parts[1])
	if err != nil || !maskAddr.Is4() {
		return SubnetInfo{}, errInvalidSubnet
	}
	bits, ok := ipv4MaskToBits(maskAddr.As4())
	if !ok {
		return SubnetInfo{}, errInvalidSubnet
	}
	return buildSubnetInfo(netip.PrefixFrom(addr, bits)), nil
}

func ipv4MaskToBits(b [4]byte) (int, bool) {
	mask := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	if bits, ok := contiguousOnes(mask); ok {
		return bits, true
	}
	// Try wildcard (inverted netmask, e.g., 0.0.1.255 -> 255.255.254.0 -> /23).
	if bits, ok := contiguousOnes(^mask); ok {
		return bits, true
	}
	return 0, false
}

func contiguousOnes(mask uint32) (int, bool) {
	// A contiguous 1s prefix followed by 0s satisfies: (~mask + 1) & ~mask == 0.
	inv := ^mask
	if (inv & (inv + 1)) != 0 {
		return 0, false
	}
	bits := 0
	for bits < 32 && (mask&(uint32(1)<<(31-bits))) != 0 {
		bits++
	}
	return bits, true
}

func buildSubnetInfo(prefix netip.Prefix) SubnetInfo {
	masked := prefix.Masked()
	addr := masked.Addr()
	bits := masked.Bits()
	info := SubnetInfo{
		Prefix:    masked,
		InputAddr: prefix.Addr(),
		Network:   masked.String(),
		Scope:     classifyScope(addr),
	}

	if addr.Is4() {
		var mask uint32
		if bits > 0 {
			mask = ^uint32(0) << (32 - bits)
		}
		wild := ^mask
		ip := ipv4ToUint32(addr.As4())
		netIP := ip & mask
		bcastIP := netIP | wild

		info.Netmask = uint32ToIPv4(mask).String()
		info.Wildcard = uint32ToIPv4(wild).String()
		info.Broadcast = uint32ToIPv4(bcastIP).String()

		switch bits {
		case 32:
			info.FirstHost = addr.String()
			info.LastHost = addr.String()
			info.UsableHosts = "1"
		case 31:
			info.FirstHost = uint32ToIPv4(netIP).String()
			info.LastHost = uint32ToIPv4(bcastIP).String()
			info.UsableHosts = "2 (RFC 3021)"
		default:
			info.FirstHost = uint32ToIPv4(netIP + 1).String()
			info.LastHost = uint32ToIPv4(bcastIP - 1).String()
			total := uint64(1) << (32 - bits)
			if total >= 2 {
				info.UsableHosts = fmt.Sprintf("%d", total-2)
			} else {
				info.UsableHosts = "0"
			}
		}
		return info
	}

	// IPv6
	info.Netmask = fmt.Sprintf("/%d", bits)
	first := addr.As16()
	last := first
	for i := bits; i < 128; i++ {
		last[i/8] |= 1 << (7 - uint(i%8))
	}
	info.FirstHost = netip.AddrFrom16(first).String()
	info.LastHost = netip.AddrFrom16(last).String()
	count := new(big.Int).Lsh(big.NewInt(1), uint(128-bits))
	info.UsableHosts = count.String()
	return info
}

func ipv4ToUint32(b [4]byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func uint32ToIPv4(v uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

func classifyScope(addr netip.Addr) string {
	switch {
	case addr.IsLoopback():
		return "Loopback"
	case addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast():
		return "Link-Local"
	case addr.IsMulticast():
		return "Multicast"
	case addr.IsPrivate():
		if addr.Is6() {
			return "ULA (fc00::/7)"
		}
		return "Private (RFC 1918)"
	case addr.Is4():
		cgnat := netip.MustParsePrefix("100.64.0.0/10")
		if cgnat.Contains(addr) {
			return "CGNAT (RFC 6598)"
		}
		for _, doc := range []string{"192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24"} {
			if netip.MustParsePrefix(doc).Contains(addr) {
				return "Documentation"
			}
		}
		if addr.IsUnspecified() {
			return "Unspecified"
		}
		return "Public / Global"
	default:
		doc6 := netip.MustParsePrefix("2001:db8::/32")
		if doc6.Contains(addr) {
			return "Documentation"
		}
		if addr.IsUnspecified() {
			return "Unspecified"
		}
		return "Public / Global"
	}
}

// MACInfo holds normalized representations and OUI vendor metadata for a 48-bit
// Ethernet MAC address.
type MACInfo struct {
	Bytes               [6]byte
	Colon               string
	Huawei              string
	Cisco               string
	OUI                 string
	Vendor              string
	Multicast           bool
	LocallyAdministered bool
}

// ParseMAC parses colon, hyphen, Cisco-dot, Huawei-hyphen, or bare hex 48-bit
// MAC addresses and returns normalized vendor formats plus OUI lookup.
func ParseMAC(input string) (MACInfo, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return MACInfo{}, errInvalidMAC
	}
	var hexBuf [12]byte
	n := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case c == ':' || c == '-' || c == '.':
			continue
		case (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
			if n >= 12 {
				return MACInfo{}, errInvalidMAC
			}
			if c >= 'A' && c <= 'F' {
				c = c - 'A' + 'a'
			}
			hexBuf[n] = c
			n++
		default:
			return MACInfo{}, errInvalidMAC
		}
	}
	if n != 12 {
		return MACInfo{}, errInvalidMAC
	}
	// Require consistent separator pattern if separators are used, so random
	// hex-like text with arbitrary punctuation does not falsely parse as a MAC.
	sepCount := strings.Count(trimmed, ":") + strings.Count(trimmed, "-") + strings.Count(trimmed, ".")
	if sepCount > 0 {
		validPattern := len(trimmed) == 17 && (trimmed[2] == ':' || trimmed[2] == '-') ||
			len(trimmed) == 14 && (trimmed[4] == '.' || trimmed[4] == '-')
		if !validPattern {
			return MACInfo{}, errInvalidMAC
		}
	}

	var raw [6]byte
	for i := 0; i < 6; i++ {
		raw[i] = hexVal(hexBuf[i*2])<<4 | hexVal(hexBuf[i*2+1])
	}
	oui := fmt.Sprintf("%02x:%02x:%02x", raw[0], raw[1], raw[2])
	return MACInfo{
		Bytes:               raw,
		Colon:               fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", raw[0], raw[1], raw[2], raw[3], raw[4], raw[5]),
		Huawei:              fmt.Sprintf("%02x%02x-%02x%02x-%02x%02x", raw[0], raw[1], raw[2], raw[3], raw[4], raw[5]),
		Cisco:               fmt.Sprintf("%02x%02x.%02x%02x.%02x%02x", raw[0], raw[1], raw[2], raw[3], raw[4], raw[5]),
		OUI:                 oui,
		Vendor:              LookupOUI(oui),
		Multicast:           (raw[0] & 0x01) != 0,
		LocallyAdministered: (raw[0] & 0x02) != 0,
	}, nil
}

func hexVal(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return 0
	}
}

// LookupOUI returns the vendor name for a normalized "xx:xx:xx" OUI prefix, or
// empty string when the prefix is not in the built-in offline table.
func LookupOUI(oui string) string {
	return ouiVendors[strings.ToLower(strings.TrimSpace(oui))]
}

var ouiVendors = map[string]string{
	// Virtualization / Hypervisors
	"00:50:56": "VMware",
	"00:0c:29": "VMware",
	"00:05:69": "VMware",
	"00:1c:14": "VMware",
	"00:15:5d": "Microsoft Hyper-V",
	"00:03:ff": "Microsoft Virtual PC",
	"52:54:00": "QEMU / KVM",
	"00:16:3e": "Xen",
	"08:00:27": "Oracle VirtualBox",
	"0a:00:27": "Oracle VirtualBox",

	// Cisco
	"00:00:0c": "Cisco",
	"00:01:42": "Cisco",
	"00:01:43": "Cisco",
	"00:01:64": "Cisco",
	"00:01:96": "Cisco",
	"00:01:97": "Cisco",
	"00:01:c7": "Cisco",
	"00:01:c9": "Cisco",
	"00:02:16": "Cisco",
	"00:02:4a": "Cisco",
	"00:02:b9": "Cisco",
	"00:02:fc": "Cisco",
	"00:03:6b": "Cisco",
	"00:04:9a": "Cisco",
	"00:05:9a": "Cisco",
	"00:06:28": "Cisco",
	"00:07:84": "Cisco",
	"00:09:e8": "Cisco",
	"00:0c:85": "Cisco",
	"00:0d:ed": "Cisco",
	"00:0e:83": "Cisco",
	"00:11:20": "Cisco",
	"00:12:00": "Cisco",
	"00:13:19": "Cisco",
	"00:14:1c": "Cisco",
	"00:15:2b": "Cisco",
	"00:16:46": "Cisco",
	"00:17:94": "Cisco",
	"00:18:18": "Cisco",
	"00:19:55": "Cisco",
	"00:1a:a1": "Cisco",
	"00:1b:0d": "Cisco",
	"00:1c:0e": "Cisco",
	"00:1d:45": "Cisco",
	"00:1e:13": "Cisco",
	"00:1f:6c": "Cisco",
	"00:21:55": "Cisco",
	"00:22:55": "Cisco",
	"00:23:04": "Cisco",
	"00:24:14": "Cisco",
	"00:25:45": "Cisco",
	"00:26:0b": "Cisco",
	"00:40:96": "Cisco",
	"00:50:0b": "Cisco",
	"00:60:2f": "Cisco",
	"00:60:47": "Cisco",
	"00:90:21": "Cisco",
	"00:d0:58": "Cisco",
	"c8:4c:75": "Cisco",

	// Huawei
	"00:e0:fc": "Huawei",
	"00:18:82": "Huawei",
	"00:25:9e": "Huawei",
	"00:46:4b": "Huawei",
	"04:bd:70": "Huawei",
	"04:f9:38": "Huawei",
	"08:19:a6": "Huawei",
	"10:1b:54": "Huawei",
	"20:08:ed": "Huawei",
	"28:6e:d4": "Huawei",
	"34:6b:d3": "Huawei",
	"48:46:fb": "Huawei",
	"54:89:98": "Huawei",
	"70:7b:e8": "Huawei",
	"80:fb:06": "Huawei",
	"88:cf:98": "Huawei",
	"9c:28:ef": "Huawei",
	"ac:85:3d": "Huawei",
	"bc:76:70": "Huawei",
	"c8:d1:5e": "Huawei",
	"d4:6a:a8": "Huawei",
	"e0:24:7f": "Huawei",
	"f4:55:9c": "Huawei",

	// H3C
	"00:0f:e2": "H3C",
	"00:23:89": "H3C",
	"38:22:d6": "H3C",
	"58:66:ba": "H3C",
	"70:f9:6d": "H3C",
	"74:25:8a": "H3C",
	"80:f6:2e": "H3C",
	"9c:d6:43": "H3C",
	"b8:af:67": "H3C",
	"dc:d2:fc": "H3C",

	// Ruijie
	"00:1a:a9": "Ruijie",
	"00:d0:f8": "Ruijie",
	"14:14:4b": "Ruijie",
	"30:0d:9e": "Ruijie",
	"58:69:6c": "Ruijie",
	"80:05:88": "Ruijie",
	"b4:05:66": "Ruijie",
	"ec:b9:70": "Ruijie",

	// Juniper
	"00:05:85": "Juniper",
	"00:10:db": "Juniper",
	"00:12:1e": "Juniper",
	"00:14:f6": "Juniper",
	"00:17:cb": "Juniper",
	"00:19:e2": "Juniper",
	"00:1b:c0": "Juniper",
	"00:1f:12": "Juniper",
	"00:21:59": "Juniper",
	"00:23:9c": "Juniper",
	"00:26:88": "Juniper",
	"28:c0:da": "Juniper",
	"3c:61:04": "Juniper",
	"54:e0:32": "Juniper",
	"84:18:88": "Juniper",
	"b0:c6:9a": "Juniper",

	// Arista
	"00:1c:73": "Arista",
	"28:99:3a": "Arista",
	"44:4c:a8": "Arista",
	"74:83:ef": "Arista",
	"94:8e:d3": "Arista",

	// HPE / Aruba
	"00:0b:86": "Aruba / HPE",
	"00:1a:1e": "Aruba / HPE",
	"00:24:6c": "Aruba / HPE",
	"18:64:72": "Aruba / HPE",
	"20:4c:03": "Aruba / HPE",
	"24:de:c6": "Aruba / HPE",
	"94:b4:0f": "Aruba / HPE",
	"d8:c7:c8": "Aruba / HPE",

	// Fortinet / Palo Alto / MikroTik / TP-Link
	"00:09:0f": "Fortinet",
	"08:5b:0e": "Fortinet",
	"70:4c:a5": "Fortinet",
	"90:6c:ac": "Fortinet",
	"e8:ed:05": "Fortinet",
	"00:1b:17": "Palo Alto",
	"00:86:9c": "Palo Alto",
	"b4:0c:25": "Palo Alto",
	"00:0c:42": "MikroTik",
	"4c:5e:0c": "MikroTik",
	"64:d1:54": "MikroTik",
	"b8:69:f4": "MikroTik",
	"cc:2d:e0": "MikroTik",
	"d4:ca:6d": "MikroTik",
	"e4:8d:8c": "MikroTik",
	"00:0a:eb": "TP-Link",
	"14:cc:20": "TP-Link",
	"50:c7:bf": "TP-Link",
	"b0:4e:26": "TP-Link",
	"c0:25:e9": "TP-Link",
	"f4:f2:6d": "TP-Link",

	// NIC / Server / Endpoint vendors
	"00:02:b3": "Intel",
	"00:0e:0c": "Intel",
	"00:15:17": "Intel",
	"00:1b:21": "Intel",
	"3c:fd:fe": "Intel",
	"68:05:ca": "Intel",
	"a0:36:9f": "Intel",
	"b4:96:91": "Intel",
	"00:e0:4c": "Realtek",
	"4c:ed:fb": "Realtek",
	"74:d4:35": "Realtek",
	"c8:7f:54": "Realtek",
	"00:02:c9": "Mellanox / NVIDIA",
	"24:8a:07": "Mellanox / NVIDIA",
	"50:6b:4b": "Mellanox / NVIDIA",
	"b8:59:9f": "Mellanox / NVIDIA",
	"e4:1d:2d": "Mellanox / NVIDIA",
	"00:06:5b": "Dell",
	"00:14:22": "Dell",
	"18:03:73": "Dell",
	"b0:83:fe": "Dell",
	"f8:bc:12": "Dell",
	"00:03:93": "Apple",
	"00:0a:95": "Apple",
	"3c:07:54": "Apple",
	"a4:5e:60": "Apple",
}
