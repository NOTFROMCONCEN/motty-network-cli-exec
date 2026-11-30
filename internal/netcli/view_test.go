package netcli

import "testing"

func TestDetectView(t *testing.T) {
	tests := []struct {
		platform string
		line     string
		wantOK   bool
		wantKind ViewKind
		wantSub  string
	}{
		{"huawei_vrp", "<Core-SW1>", true, ViewUser, ""},
		{"huawei_vrp", "[~Core-SW1]", true, ViewSystem, ""},
		{"h3c_comware", "[Core-SW1-GigabitEthernet0/0/1]", true, ViewConfig, "GigabitEthernet0/0/1"},
		{"cisco_ios", "Router>", true, ViewUser, ""},
		{"cisco_ios", "Router#", true, ViewPrivileged, ""},
		{"cisco_ios", "Router(config-if)#", true, ViewConfig, "config-if"},
		{"ruijie_rgos", "RG-S5750(config)#", true, ViewConfig, "config"},
		{"maipu_mypower", "MyPower#", true, ViewPrivileged, ""},
		{"generic", "<Core-SW1>", false, ViewUnknown, ""},
		{"huawei_vrp", "ordinary output", false, ViewUnknown, ""},
	}
	for _, tc := range tests {
		got, ok := DetectView(tc.platform, tc.line)
		if ok != tc.wantOK {
			t.Errorf("DetectView(%q, %q) ok=%v, want %v", tc.platform, tc.line, ok, tc.wantOK)
			continue
		}
		if ok && (got.Kind != tc.wantKind || got.Detail != tc.wantSub) {
			t.Errorf("DetectView(%q, %q) = %+v, want kind=%v detail=%q", tc.platform, tc.line, got, tc.wantKind, tc.wantSub)
		}
	}
}

func TestQuickCommand(t *testing.T) {
	if cmd, ok := QuickCommand("huawei_vrp", PromptView{Kind: ViewSystem}, QuickMAC); !ok || cmd != "display mac-address" {
		t.Fatalf("huawei mac = %q, %v", cmd, ok)
	}
	if cmd, ok := QuickCommand("cisco_ios", PromptView{Kind: ViewPrivileged}, QuickInterfaces); !ok || cmd != "show ip interface brief" {
		t.Fatalf("cisco interfaces = %q, %v", cmd, ok)
	}
	if cmd, ok := QuickCommand("cisco_ios", PromptView{Kind: ViewConfig, Detail: "config-if"}, QuickRoutes); !ok || cmd != "do show ip route" {
		t.Fatalf("cisco config-mode routes = %q, %v", cmd, ok)
	}
	if _, ok := QuickCommand("generic", PromptView{}, QuickFacts); ok {
		t.Fatal("generic platform returned a quick command")
	}
}
