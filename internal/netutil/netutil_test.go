package netutil

import "testing"

func TestParseSubnetIPv4CIDRMaskAndWildcard(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantNet   string
		wantMask  string
		wantWild  string
		wantBcast string
		wantFirst string
		wantLast  string
		wantHosts string
		wantScope string
	}{
		{
			name:      "cidr23",
			input:     "10.12.34.5/23",
			wantNet:   "10.12.34.0/23",
			wantMask:  "255.255.254.0",
			wantWild:  "0.0.1.255",
			wantBcast: "10.12.35.255",
			wantFirst: "10.12.34.1",
			wantLast:  "10.12.35.254",
			wantHosts: "510",
			wantScope: "Private (RFC 1918)",
		},
		{
			name:      "netmask",
			input:     "192.168.10.20 255.255.255.240",
			wantNet:   "192.168.10.16/28",
			wantMask:  "255.255.255.240",
			wantWild:  "0.0.0.15",
			wantBcast: "192.168.10.31",
			wantFirst: "192.168.10.17",
			wantLast:  "192.168.10.30",
			wantHosts: "14",
			wantScope: "Private (RFC 1918)",
		},
		{
			name:      "wildcard",
			input:     "172.16.4.10 0.0.3.255",
			wantNet:   "172.16.4.0/22",
			wantMask:  "255.255.252.0",
			wantWild:  "0.0.3.255",
			wantBcast: "172.16.7.255",
			wantFirst: "172.16.4.1",
			wantLast:  "172.16.7.254",
			wantHosts: "1022",
			wantScope: "Private (RFC 1918)",
		},
		{
			name:      "slash31",
			input:     "100.64.1.0/31",
			wantNet:   "100.64.1.0/31",
			wantMask:  "255.255.255.254",
			wantWild:  "0.0.0.1",
			wantBcast: "100.64.1.1",
			wantFirst: "100.64.1.0",
			wantLast:  "100.64.1.1",
			wantHosts: "2 (RFC 3021)",
			wantScope: "CGNAT (RFC 6598)",
		},
		{
			name:      "slash32",
			input:     "8.8.8.8",
			wantNet:   "8.8.8.8/32",
			wantMask:  "255.255.255.255",
			wantWild:  "0.0.0.0",
			wantBcast: "8.8.8.8",
			wantFirst: "8.8.8.8",
			wantLast:  "8.8.8.8",
			wantHosts: "1",
			wantScope: "Public / Global",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseSubnet(tc.input)
			if err != nil {
				t.Fatalf("ParseSubnet(%q): %v", tc.input, err)
			}
			if got.Network != tc.wantNet || got.Netmask != tc.wantMask || got.Wildcard != tc.wantWild ||
				got.Broadcast != tc.wantBcast || got.FirstHost != tc.wantFirst || got.LastHost != tc.wantLast ||
				got.UsableHosts != tc.wantHosts || got.Scope != tc.wantScope {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestParseSubnetIPv6AndInvalid(t *testing.T) {
	got, err := ParseSubnet("2001:db8:1::42/64")
	if err != nil {
		t.Fatalf("IPv6 ParseSubnet: %v", err)
	}
	if got.Network != "2001:db8:1::/64" || got.FirstHost != "2001:db8:1::" || got.LastHost != "2001:db8:1:0:ffff:ffff:ffff:ffff" {
		t.Fatalf("IPv6 = %+v", got)
	}
	for _, bad := range []string{"", "10.0.0.1/33", "10.0.0.1 255.0.255.0", "not-an-ip"} {
		if _, err := ParseSubnet(bad); err == nil {
			t.Errorf("ParseSubnet(%q) succeeded, want error", bad)
		}
	}
}

func TestParseMACAndLookupOUI(t *testing.T) {
	for _, input := range []string{"00:50:56:ab:cd:ef", "0050-56ab-cdef", "0050.56AB.CDEF", "005056abcdef"} {
		got, err := ParseMAC(input)
		if err != nil {
			t.Fatalf("ParseMAC(%q): %v", input, err)
		}
		if got.Colon != "00:50:56:ab:cd:ef" || got.Huawei != "0050-56ab-cdef" || got.Cisco != "0050.56ab.cdef" || got.Vendor != "VMware" {
			t.Fatalf("ParseMAC(%q) = %+v", input, got)
		}
	}
	if got, err := ParseMAC("00e0-fc12-3456"); err != nil || got.Vendor != "Huawei" {
		t.Fatalf("Huawei MAC = %+v, %v", got, err)
	}
	if _, err := ParseMAC("12:34:56"); err == nil {
		t.Fatal("accepted short MAC")
	}
}
