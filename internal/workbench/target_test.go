package workbench

import (
	"errors"
	"strings"
	"testing"
)

func TestParseTargetReadsTheWaysPeopleWriteAHost(t *testing.T) {
	for input, want := range map[string]target{
		"example.com":                  {"", "example.com", 22, false},
		"  example.com  ":              {"", "example.com", 22, false},
		"deploy@example.com":           {"deploy", "example.com", 22, false},
		"deploy@example.com:2222":      {"deploy", "example.com", 2222, true},
		"example.com:2222":             {"", "example.com", 2222, true},
		"192.168.1.1":                  {"", "192.168.1.1", 22, false},
		"tester@127.0.0.1:2222":        {"tester", "127.0.0.1", 2222, true},
		"ssh deploy@example.com":       {"deploy", "example.com", 22, false},
		"ssh -p 2200 deploy@host":      {"deploy", "host", 2200, true},
		"ssh -p2200 host":              {"", "host", 2200, true},
		"ssh host -p 2200":             {"", "host", 2200, true},
		"deploy@host:22 ssh":           {},
		"user@[::1]:2222":              {"user", "::1", 2222, true},
		"user@[::1]":                   {"user", "::1", 22, false},
		"::1":                          {"", "::1", 22, false},
		"2001:db8::1":                  {"", "2001:db8::1", 22, false},
		"my_host-01.local":             {"", "my_host-01.local", 22, false},
		"first.last@example.com":       {"first.last", "example.com", 22, false},
		"a@b@example.com":              {"a@b", "example.com", 22, false},
		"ssh -p 2200 deploy@host:2300": {"deploy", "host", 2200, true}, // an explicit -p wins
		"ssh -l deploy host":           {"deploy", "host", 22, false},
		"ssh -ldeploy host":            {"deploy", "host", 22, false},
		"ssh -l other deploy@host":     {"deploy", "host", 22, false}, // user@host wins over -l
		"ssh://deploy@host:2222":       {"deploy", "host", 2222, true},
		"ssh://deploy@host:2222/":      {"deploy", "host", 2222, true},
		"SSH://host/":                  {"", "host", 22, false},
		"ssh://[::1]:2200":             {"", "::1", 2200, true},
		"fe80::1%en0":                  {"", "fe80::1%en0", 22, false},
		"deploy@[fe80::1%en0]:2222":    {"deploy", "fe80::1%en0", 2222, true},
	} {
		got, _, _, err := parseTarget(input)
		if input == "deploy@host:22 ssh" { // two destinations
			if err == nil {
				t.Errorf("%q: two destinations were accepted: %+v", input, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("parseTarget(%q) = %+v, %v; want %+v", input, got, err, want)
		}
	}
}

func TestParseTargetRejectsWhatItWouldHaveToGuess(t *testing.T) {
	for _, input := range []string{
		"", "   ", "ssh", "@host", "user@", "user@:22", "host:0", "host:65536", "host:abc", "host:-1",
		"-p", "ssh -p", "ssh -p 99999 host", "ssh -o StrictHostKeyChecking=no host", "ssh -i key host", "-pw", "-pw secret",
		"two words", "host name", "-leading.dash", "bad/host", "bad host:22", "user@host:22:33x",
		"[::1", "[::1]x", "[]:22", "fe80::1%", "fe80::1%en0:22",
		"example.com%zone", "ssh://host/path", "ssh://host?x=1", "ssh://", "ssh:// host", "ssh://host#frag", "ssh -l", "ssh -l user",
	} {
		if got, _, _, err := parseTarget(input); err == nil {
			t.Errorf("parseTarget(%q) = %+v, want an error", input, got)
		}
	}
}

func TestParseConnectionReadsTelnetToo(t *testing.T) {
	for input, want := range map[string]connection{
		"telnet host":             {target: target{"", "host", 23, false}, protocol: protocolTelnet, explicitProtocol: true},
		"telnet host 2323":        {target: target{"", "host", 2323, true}, protocol: protocolTelnet, explicitProtocol: true},
		"telnet://host/":          {target: target{"", "host", 23, false}, protocol: protocolTelnet, explicitProtocol: true},
		"telnet://host:2323":      {target: target{"", "host", 2323, true}, protocol: protocolTelnet, explicitProtocol: true},
		"TELNET://[::1]:9":        {target: target{"", "::1", 9, true}, protocol: protocolTelnet, explicitProtocol: true},
		"ssh deploy@host":         {target: target{"deploy", "host", 22, false}, protocol: protocolSSH, explicitProtocol: true},
		"ssh://deploy@host:2200/": {target: target{"deploy", "host", 2200, true}, protocol: protocolSSH, explicitProtocol: true},
		// A bare address says where, not how.
		"deploy@host:2200": {target: target{"deploy", "host", 2200, true}, protocol: protocolSSH},
	} {
		got, err := parseConnection(input)
		if err != nil || got != want {
			t.Errorf("parseConnection(%q) = %+v, %v; want %+v", input, got, err, want)
		}
	}
	for _, input := range []string{"telnet", "telnet host 0", "telnet host x", "telnet host 1 2", "telnet://", "telnet://bad host", "telnet://host/path"} {
		if got, err := parseConnection(input); err == nil {
			t.Errorf("parseConnection(%q) = %+v, want an error", input, got)
		}
	}
}

func TestParseConnectionReadsRemoteDesktopLinks(t *testing.T) {
	for input, want := range map[string]connection{
		"rdp://alice@win.example/":        {target: target{"alice", "win.example", defaultRDPPort, false}, protocol: protocolRDP, explicitProtocol: true},
		"rdp://win.example:3390":          {target: target{"", "win.example", 3390, false}, protocol: protocolRDP, explicitProtocol: true},
		"RDP://alice@[::1]:3389":          {target: target{"alice", "::1", defaultRDPPort, false}, protocol: protocolRDP, explicitProtocol: true},
		"vnc://desk.example":              {target: target{"", "desk.example", defaultVNCPort, false}, protocol: protocolVNC, explicitProtocol: true},
		"vnc://ops@desk.example:5902/":    {target: target{"ops", "desk.example", 5902, false}, protocol: protocolVNC, explicitProtocol: true},
		"rdp+ssh://alice@win.example":     {target: target{"alice", "win.example", defaultRDPPort, false}, protocol: protocolRDP, viaSSH: true, explicitProtocol: true},
		"vnc+ssh://ops@desk.example:5901": {target: target{"ops", "desk.example", 5901, false}, protocol: protocolVNC, viaSSH: true, explicitProtocol: true},
		// A desktop link may carry the password in its userinfo, as an SSH link does.
		"rdp://alice:p%20w@win.example": {target: target{"alice", "win.example", defaultRDPPort, false}, protocol: protocolRDP, password: "p w", explicitProtocol: true},
	} {
		got, err := parseConnection(input)
		if err != nil || got != want {
			t.Errorf("parseConnection(%q) = %+v, %v; want %+v", input, got, err, want)
		}
	}
	for _, input := range []string{
		"rdp://", "rdp:///", "vnc://", "vnc:///", "rdp+ssh://", "vnc+ssh:///",
		"rdp://bad host", "rdp://user@", "rdp://host:0", "rdp://host:65536", "rdp://host/path",
	} {
		if got, err := parseConnection(input); err == nil {
			t.Errorf("parseConnection(%q) = %+v, want an error", input, got)
		}
	}
}

func TestParseTargetReadsAPasswordOnlyFromAURL(t *testing.T) {
	for _, test := range []struct {
		input    string
		want     target
		password string
	}{
		{"ssh://bob:s%40cret@host:2222/", target{"bob", "host", 2222, true}, "s@cret"},
		{"sftp://bob:pa%20ss@host/", target{"bob", "host", 22, false}, "pa ss"},
		{"SSH://bob:pw@[::1]:2200", target{"bob", "::1", 2200, true}, "pw"},
		{"ssh://bob@host", target{"bob", "host", 22, false}, ""},
		{"ssh://bob:@host", target{"bob", "host", 22, false}, ""},
		{"-p 2222 -l bob -pw secret host", target{"bob", "host", 2222, false}, "secret"},
		// Typed forms keep their old meaning: the colon is part of the login.
		{"bob:pw@host", target{"bob:pw", "host", 22, false}, ""},
	} {
		got, password, _, err := parseTarget(test.input)
		if err != nil || got != test.want || password != test.password {
			t.Errorf("parseTarget(%q) = %+v, %q, %v; want %+v, %q", test.input, got, password, err, test.want, test.password)
		}
	}
	for _, input := range []string{"ssh://:pw@host", "ssh://bob:%zz@host", "ssh://bob:" + strings.Repeat("x", 5000) + "@host"} {
		if got, _, _, err := parseTarget(input); err == nil {
			t.Errorf("parseTarget(%q) = %+v, want an error", input, got)
		}
	}
}

func TestParseConnectionReadsBastionClientLinks(t *testing.T) {
	for input, want := range map[string]connection{
		"xshell://ssh://bob:pw@host:2222":  {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", explicitProtocol: true},
		"xshell://ssh//bob:pw@host:2222":   {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", explicitProtocol: true},
		"xshell://ssh:bob:pw@host:2222":    {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", explicitProtocol: true},
		"xshell://bob:pw@host:2222":        {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", explicitProtocol: true},
		"XSHELL://ssh://bob:pw@host:2222/": {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", explicitProtocol: true},
		"xshell://bob@host":                {target: target{"bob", "host", 22, false}, protocol: protocolSSH, explicitProtocol: true},
		"xshell://sftp://bob:pw@host:2222": {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", files: true, explicitProtocol: true},
		"sftp://bob:pw@host:2222":          {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", files: true, explicitProtocol: true},
		"xftp://sftp://bob:pw@host:2222":   {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", files: true, explicitProtocol: true},
		"xftp://sftp:bob:pw@host:2222":     {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", files: true, explicitProtocol: true},
		"xftp://bob:pw@host:2222":          {target: target{"bob", "host", 2222, true}, protocol: protocolSSH, password: "pw", files: true, explicitProtocol: true},
		"xshell://host.example.com:2222":   {target: target{"", "host.example.com", 2222, true}, protocol: protocolSSH, explicitProtocol: true},
		"xshell://ssh.example.com":         {target: target{"", "ssh.example.com", 22, false}, protocol: protocolSSH, explicitProtocol: true},
	} {
		got, err := parseConnection(input)
		if err != nil || got != want {
			t.Errorf("parseConnection(%q) = %+v, %v; want %+v", input, got, err, want)
		}
	}
	for _, input := range []string{"xftp://ftp://host", "xshell://ftp://host", "xftp://telnet://host"} {
		if got, err := parseConnection(input); !errors.Is(err, errUnsupportedLink) {
			t.Errorf("parseConnection(%q) = %+v, %v; want errUnsupportedLink", input, got, err)
		}
	}
}

func TestRedactLaunchTextHidesOnlyThePassword(t *testing.T) {
	for input, want := range map[string]string{
		"ssh://bob:secret@host:22":          "ssh://bob:***@host:22",
		"xshell://ssh://bob:secret@host:22": "xshell://ssh://bob:***@host:22",
		"xftp://bob:secret@host:22":         "xftp://bob:***@host:22",
		"ssh://bob@host:22":                 "ssh://bob@host:22",
		"-p 2222 -l bob -pw secret host":    "-p 2222 -l bob -pw *** host",
		"bob:secret@host":                   "bob:secret@host",
		"not a link":                        "not a link",
	} {
		if got := redactLaunchText(input); got != want {
			t.Errorf("redactLaunchText(%q) = %q, want %q", input, got, want)
		}
	}
}
