package netcli

import "strings"

// ViewKind classifies the CLI mode indicated by a device prompt.
type ViewKind uint8

const (
	ViewUnknown ViewKind = iota
	ViewUser
	ViewPrivileged
	ViewSystem
	ViewConfig
)

// PromptView describes the hostname, CLI mode and optional sub-view detail
// parsed from a device prompt line.
type PromptView struct {
	Host   string
	Kind   ViewKind
	Detail string
}

// ConfigLike reports whether the prompt is in a configuration-capable view
// (system view, interface view, or global/sub configuration mode).
func (v PromptView) ConfigLike() bool {
	return v.Kind == ViewSystem || v.Kind == ViewConfig
}

// DetectView parses the device's current CLI view from a prompt line using the
// specified platform table.
func DetectView(platformID, line string) (PromptView, bool) {
	p := Table(platformID)
	if !p.Shaped() {
		return PromptView{}, false
	}
	trimmed := strings.TrimSpace(line)
	host, ok := p.MatchPrompt(trimmed)
	if !ok {
		return PromptView{}, false
	}
	switch {
	case strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">"):
		return PromptView{Host: host, Kind: ViewUser}, true
	case strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]"):
		inner := strings.TrimLeft(trimmed[1:len(trimmed)-1], "~*")
		if subHost, detail, ok := splitBracketSubview(inner); ok {
			return PromptView{Host: subHost, Kind: ViewConfig, Detail: detail}, true
		}
		return PromptView{Host: inner, Kind: ViewSystem}, true
	case strings.HasSuffix(trimmed, ">"):
		return PromptView{Host: host, Kind: ViewUser}, true
	case strings.HasSuffix(trimmed, "#"):
		prefix := strings.TrimSuffix(trimmed, "#")
		if _, detail, hasParen := strings.Cut(prefix, "("); hasParen && strings.HasSuffix(detail, ")") {
			detail = strings.TrimSuffix(detail, ")")
			return PromptView{Host: host, Kind: ViewConfig, Detail: detail}, true
		}
		return PromptView{Host: host, Kind: ViewPrivileged}, true
	}
	return PromptView{}, false
}

var vrpSubviewPrefixes = []string{
	"gigabitethernet", "xgigabitethernet", "m-gigabitethernet", "ethernet", "eth-trunk",
	"100ge", "40ge", "25ge", "10ge", "xge", "ge", "vlanif", "loopback", "tunnel",
	"null", "meth", "bridge-domain", "nve", "vsi", "vlan", "ospf", "bgp", "isis",
	"rip", "acl", "aaa", "ui-", "line-", "vty", "con", "aux", "diagnose", "mpls",
	"l2vpn", "ike", "ipsec", "pki", "wlan", "stack", "irf", "port-group", "traffic",
	"qos", "route-policy", "ip-prefix", "bfd", "nqa", "vrrp", "stp", "dhcp", "nat",
	"security-zone", "zone",
}

func splitBracketSubview(inner string) (host, detail string, ok bool) {
	slashIdx := -1
	for i := 0; i < len(inner); i++ {
		if inner[i] != '-' || i == 0 || i+1 >= len(inner) {
			continue
		}
		rest := inner[i+1:]
		lower := strings.ToLower(rest)
		for _, prefix := range vrpSubviewPrefixes {
			if strings.HasPrefix(lower, prefix) {
				return inner[:i], rest, true
			}
		}
		if strings.Contains(rest, "/") {
			slashIdx = i
		}
	}
	if slashIdx > 0 {
		return inner[:slashIdx], inner[slashIdx+1:], true
	}
	return "", "", false
}

// QuickAction identifies a cross-vendor read-only diagnostic check.
type QuickAction string

const (
	QuickFacts      QuickAction = "facts"
	QuickInterfaces QuickAction = "interfaces"
	QuickMAC        QuickAction = "mac"
	QuickARP        QuickAction = "arp"
	QuickRoutes     QuickAction = "routes"
	QuickConfig     QuickAction = "config"
)

// QuickCommand returns the read-only diagnostic command for platformID and
// action, adapting to configuration view (for example, prepending "do " on
// IOS-family platforms when in "(config)#" mode).
func QuickCommand(platformID string, view PromptView, action QuickAction) (string, bool) {
	switch platformID {
	case "huawei_vrp", "h3c_comware":
		switch action {
		case QuickFacts:
			return "display version", true
		case QuickInterfaces:
			return "display interface brief", true
		case QuickMAC:
			return "display mac-address", true
		case QuickARP:
			return "display arp", true
		case QuickRoutes:
			return "display ip routing-table", true
		case QuickConfig:
			return "display current-configuration", true
		}
	case "cisco_ios", "ruijie_rgos", "maipu_mypower":
		var cmd string
		switch action {
		case QuickFacts:
			cmd = "show version"
		case QuickInterfaces:
			cmd = "show ip interface brief"
		case QuickMAC:
			cmd = "show mac address-table"
		case QuickARP:
			cmd = "show arp"
		case QuickRoutes:
			cmd = "show ip route"
		case QuickConfig:
			cmd = "show running-config"
		}
		if cmd == "" {
			return "", false
		}
		if view.Kind == ViewConfig {
			return "do " + cmd, true
		}
		return cmd, true
	}

	p := Table(platformID)
	if p == nil || p.ID == GenericID {
		return "", false
	}
	switch action {
	case QuickFacts:
		if cmd := p.FactsCommand(); cmd != "" {
			return cmd, true
		}
	case QuickInterfaces:
		if cmd := p.InterfaceCommand(); cmd != "" {
			return cmd, true
		}
	case QuickConfig:
		if cmd := p.ConfigCommand(); cmd != "" {
			return cmd, true
		}
	}
	return "", false
}
