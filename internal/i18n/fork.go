package i18n

// ForkMessages are the texts of this fork's own UI additions. They live in one
// file so an upstream rebase never meets them: a fork-only file cannot
// conflict, the way internal/update/fork.go keeps the fork's release machinery
// out of the merge. The Chinese and Traditional tables follow the side-catalog
// naming (chineseFork, traditionalFork) so tools/zhtw/gen.py renames the
// reference when it regenerates the Traditional catalog from the Simplified
// one; traditionalFork's wording mirrors what the generator's term list
// produces.

// ForkMessages holds the fork-only surfaces' strings: the terminal status bar
// and the compact-density choice.
type ForkMessages struct {
	// The status bar's settings row and its empty state.
	StatusBarRow          string
	StatusBarDescription  string
	StatusBarNoSession    string
	StatusBarLogColorHint string

	// Connection phases the bar names while a session is not connected yet.
	StatusBarConnecting     string
	StatusBarAuthenticating string

	// The tool rail's fold button and handle (toolbar_rail_fold.go).
	RailFoldHint   string
	RailExpandHint string

	// The compact-density choice row.
	CompactDensityRow         string
	CompactDensityDescription string
	CompactDensityStandard    string
	CompactDensityCompact     string

	// Network-engineering CLI view & quick troubleshooting bar.
	CLIViewUser             string
	CLIViewPrivileged       string
	CLIViewSystem           string
	CLIViewConfig           string
	QuickFacts              string
	QuickInterfaces         string
	QuickMAC                string
	QuickARP                string
	QuickRoutes             string
	QuickConfig             string
	QuickOpPlatformRequired string
	QuickOpDisconnected     string

	// Cutover guard (high-risk paste & broadcast confirmation).
	CutoverGuardRow         string
	CutoverGuardDescription string
	CutoverGuardTitle       string
	CutoverGuardPasteFmt    string
	CutoverGuardBroadFmt    string
	CutoverGuardDanger      string
	CutoverGuardSend        string
	CutoverGuardSendLocal   string

	// Offline network calculator & MAC OUI toolbox.
	NetToolsPill           string
	NetToolsTitle          string
	NetToolsDescription    string
	NetToolsSubnetTab      string
	NetToolsMACTab         string
	NetToolsSubnetInput    string
	NetToolsSubnetHint     string
	NetToolsMACInput       string
	NetToolsMACHint        string
	NetToolsCopy           string
	NetToolsCopiedFmt      string
	NetToolsMenuSubnet     string
	NetToolsMenuMACFmt     string
	NetToolsInvalidSubnet  string
	NetToolsInvalidMAC     string
	NetToolsUnknownVendor  string
	NetToolsFieldNetwork   string
	NetToolsFieldMask      string
	NetToolsFieldWildcard  string
	NetToolsFieldBroadcast string
	NetToolsFieldRange     string
	NetToolsFieldHosts     string
	NetToolsFieldScope     string
	NetToolsFieldVendor    string
	NetToolsFieldMACColon  string
	NetToolsFieldMACHuawei string
	NetToolsFieldMACCisco  string
	NetToolsFieldMACType   string

	// TFTP server inside the file-sharing workspace.
	FileServerTabHTTP   string
	FileServerTabTFTP   string
	TFTPTitle           string
	TFTPDescription     string
	TFTPStart           string
	TFTPStop            string
	TFTPPortHint        string
	TFTPAllowUpload     string
	TFTPAllowUploadHint string
	TFTPCopyCommand     string
	TFTPCommandHintFmt  string
	TFTPStartedFmt      string
	TFTPStopped         string
	TFTPStopping        string
	TFTPStartFailedFmt  string
	TFTPStopFailedFmt   string
	TFTPLastFileFmt     string
	TFTPCopiedCommand   string

	// Standalone File Server window (Xshell/Xftp style).
	FileServerWindowTitle     string
	FileServerToolbarHint     string
	FileServerOpenFolder      string
	FileServerRefreshFiles    string
	FileServerFilesTitle      string
	FileServerFilesEmpty      string
	FileServerCopyURL         string
	FileServerCopyCmd         string
	FileServerCopiedItemFmt   string
	FileServerLogTitle        string
	FileServerLogEmpty        string
	FileServerLogClear        string
	FileServerBgRunningHint   string
	FileServerColName         string
	FileServerColSize         string
	FileServerColModified     string
	FileServerColAction       string
}

var englishFork = ForkMessages{
	StatusBarRow:          "Status bar",
	StatusBarDescription:  "Show a bar under the terminals with the focused session's connection, mode and latency. Off by default.",
	StatusBarNoSession:    "No session",
	StatusBarLogColorHint: "Device log coloring",

	StatusBarConnecting:     "Connecting…",
	StatusBarAuthenticating: "Authenticating…",

	RailFoldHint:   "Collapse the tool rail",
	RailExpandHint: "Expand the tool rail",

	CompactDensityRow:         "Compact interface",
	CompactDensityDescription: "Tighter spacing and smaller controls across the window, so more terminals fit on one screen.",
	CompactDensityStandard:    "Standard",
	CompactDensityCompact:     "Compact",

	CLIViewUser:             "User",
	CLIViewPrivileged:       "Privileged",
	CLIViewSystem:           "System",
	CLIViewConfig:           "Config",
	QuickFacts:              "Version",
	QuickInterfaces:         "Interfaces",
	QuickMAC:                "MAC",
	QuickARP:                "ARP",
	QuickRoutes:             "Routes",
	QuickConfig:             "Config",
	QuickOpPlatformRequired: "Device platform is not recognized yet; choose it in host settings or wait for auto-detection.",
	QuickOpDisconnected:     "Connect to a live terminal session before running a quick check.",

	CutoverGuardRow:         "Cutover command guard",
	CutoverGuardDescription: "Confirm before pasting or broadcasting destructive or state-changing commands (reboot, reload, erase, rm -rf, undo).",
	CutoverGuardTitle:       "High-risk command detected",
	CutoverGuardPasteFmt:    "The pasted text for %s contains high-risk command(s):",
	CutoverGuardBroadFmt:    "You are about to broadcast a high-risk command to %d connected sessions:",
	CutoverGuardDanger:      "Review carefully before sending to production devices.",
	CutoverGuardSend:        "Send anyway",
	CutoverGuardSendLocal:   "Send to current pane only",

	NetToolsPill:           "Net Tools",
	NetToolsTitle:          "Offline Network Toolbox",
	NetToolsDescription:    "Subnet / wildcard mask calculator and MAC OUI vendor lookup — works completely offline.",
	NetToolsSubnetTab:      "Subnet & Wildcard",
	NetToolsMACTab:         "MAC & OUI",
	NetToolsSubnetInput:    "IP / CIDR / Mask / Wildcard",
	NetToolsSubnetHint:     "e.g. 10.12.34.5/23, 10.12.34.0 255.255.254.0, 10.12.34.0 0.0.1.255, or 2001:db8::1/64",
	NetToolsMACInput:       "MAC address",
	NetToolsMACHint:        "Supports aa:bb:cc:dd:ee:ff, aabb-ccdd-eeff, aabb.ccdd.eeff, or aabbccddeeff",
	NetToolsCopy:           "Copy",
	NetToolsCopiedFmt:      "Copied %s",
	NetToolsMenuSubnet:     "Subnet calculator (%s)",
	NetToolsMenuMACFmt:     "MAC %s (%s)",
	NetToolsInvalidSubnet:  "Enter a valid IPv4/IPv6 CIDR, IP + netmask, or IP + wildcard.",
	NetToolsInvalidMAC:     "Enter a valid 48-bit MAC address.",
	NetToolsUnknownVendor:  "Unknown vendor (not in built-in OUI table)",
	NetToolsFieldNetwork:   "Network",
	NetToolsFieldMask:      "Netmask",
	NetToolsFieldWildcard:  "Wildcard",
	NetToolsFieldBroadcast: "Broadcast",
	NetToolsFieldRange:     "Usable range",
	NetToolsFieldHosts:     "Usable hosts",
	NetToolsFieldScope:     "Scope",
	NetToolsFieldVendor:    "Vendor (OUI)",
	NetToolsFieldMACColon:  "Colon (IEEE)",
	NetToolsFieldMACHuawei: "Hyphen (Huawei/H3C)",
	NetToolsFieldMACCisco:  "Dot (Cisco)",
	NetToolsFieldMACType:   "Type",

	FileServerTabHTTP:   "HTTP Server",
	FileServerTabTFTP:   "TFTP Server",
	TFTPTitle:           "TFTP File Server",
	TFTPDescription:     "Lightweight UDP TFTP server (RFC 1350 + blksize/tsize) for switch/router firmware upgrades and config backup.",
	TFTPStart:           "Start TFTP",
	TFTPStop:            "Stop TFTP",
	TFTPPortHint:        "UDP port (standard 69; ports below 1024 may require administrator privileges on some systems)",
	TFTPAllowUpload:     "Allow device upload (WRQ)",
	TFTPAllowUploadHint: "Let devices upload configs or logs into the shared folder; off keeps the folder read-only.",
	TFTPCopyCommand:     "Copy command",
	TFTPCommandHintFmt:  "Device example: tftp %s get <filename>",
	TFTPStartedFmt:      "TFTP server listening on %s",
	TFTPStopped:         "TFTP server stopped.",
	TFTPStopping:        "Stopping TFTP server…",
	TFTPStartFailedFmt:  "Could not start TFTP server: %v",
	TFTPStopFailedFmt:   "Could not stop TFTP server: %v",
	TFTPLastFileFmt:     "Last transfer: %s",
	TFTPCopiedCommand:   "Copied TFTP command.",

	FileServerWindowTitle:   "File Server",
	FileServerToolbarHint:   "File Server (HTTP / TFTP)",
	FileServerOpenFolder:    "Open Folder",
	FileServerRefreshFiles:  "Refresh",
	FileServerFilesTitle:    "Shared Files",
	FileServerFilesEmpty:    "Folder is empty or inaccessible.",
	FileServerCopyURL:       "Copy URL",
	FileServerCopyCmd:       "Copy Cmd",
	FileServerCopiedItemFmt: "Copied: %s",
	FileServerLogTitle:      "Transfer Log",
	FileServerLogEmpty:      "No transfers recorded yet.",
	FileServerLogClear:      "Clear",
	FileServerBgRunningHint: "Closing this window keeps running servers alive in the background.",
	FileServerColName:       "Name",
	FileServerColSize:       "Size",
	FileServerColModified:   "Modified",
	FileServerColAction:     "Action",
}

var chineseFork = ForkMessages{
	StatusBarRow:          "状态栏",
	StatusBarDescription:  "在终端下方显示一条状态栏，呈现当前会话的连接、模式与延迟。默认关闭。",
	StatusBarNoSession:    "无会话",
	StatusBarLogColorHint: "设备日志着色",

	StatusBarConnecting:     "连接中…",
	StatusBarAuthenticating: "认证中…",

	RailFoldHint:   "收起工具栏",
	RailExpandHint: "展开工具栏",

	CompactDensityRow:         "紧凑界面",
	CompactDensityDescription: "整体收紧间距与控件尺寸，让一屏容纳更多终端。",
	CompactDensityStandard:    "标准",
	CompactDensityCompact:     "紧凑",

	CLIViewUser:             "用户视图",
	CLIViewPrivileged:       "特权视图",
	CLIViewSystem:           "系统视图",
	CLIViewConfig:           "配置视图",
	QuickFacts:              "版本",
	QuickInterfaces:         "接口",
	QuickMAC:                "MAC",
	QuickARP:                "ARP",
	QuickRoutes:             "路由",
	QuickConfig:             "配置",
	QuickOpPlatformRequired: "尚未识别设备平台，请在主机设置中指定平台或等待自动识别。",
	QuickOpDisconnected:     "请先连接到设备后再执行快捷命令。",

	CutoverGuardRow:         "割接高危命令拦截",
	CutoverGuardDescription: "人工粘贴或广播发送高危/变更命令（如 reboot、reload、erase、rm -rf、undo 等）前弹出确认提示。",
	CutoverGuardTitle:       "检测到高危命令",
	CutoverGuardPasteFmt:    "即将在 %s 中粘贴的内容包含高危命令：",
	CutoverGuardBroadFmt:    "即将在 %d 个已连接会话中同步广播高危命令：",
	CutoverGuardDanger:      "请确认目标设备与当前视图无误后再继续。",
	CutoverGuardSend:        "确认发送",
	CutoverGuardSendLocal:   "仅发当前窗口",

	NetToolsPill:           "网络工具",
	NetToolsTitle:          "离线网络工具箱",
	NetToolsDescription:    "子网/反掩码计算器与 MAC OUI 厂商识别，纯本地离线运行。",
	NetToolsSubnetTab:      "子网与反掩码",
	NetToolsMACTab:         "MAC 与 OUI",
	NetToolsSubnetInput:    "IP / CIDR / 掩码 / 反掩码",
	NetToolsSubnetHint:     "支持 10.12.34.5/23、10.12.34.0 255.255.254.0、10.12.34.0 0.0.1.255 或 2001:db8::1/64",
	NetToolsMACInput:       "MAC 地址",
	NetToolsMACHint:        "支持 aa:bb:cc:dd:ee:ff、aabb-ccdd-eeff、aabb.ccdd.eeff 或 aabbccddeeff",
	NetToolsCopy:           "复制",
	NetToolsCopiedFmt:      "已复制 %s",
	NetToolsMenuSubnet:     "子网计算 (%s)",
	NetToolsMenuMACFmt:     "查看 MAC %s（%s）",
	NetToolsInvalidSubnet:  "请输入有效的 IPv4/IPv6 CIDR、IP+子网掩码或 IP+反掩码。",
	NetToolsInvalidMAC:     "请输入有效的 48 位 MAC 地址。",
	NetToolsUnknownVendor:  "未知厂商（内置 OUI 表未收录）",
	NetToolsFieldNetwork:   "网络地址",
	NetToolsFieldMask:      "子网掩码",
	NetToolsFieldWildcard:  "反掩码",
	NetToolsFieldBroadcast: "广播地址",
	NetToolsFieldRange:     "可用范围",
	NetToolsFieldHosts:     "可用主机数",
	NetToolsFieldScope:     "地址类型",
	NetToolsFieldVendor:    "厂商 (OUI)",
	NetToolsFieldMACColon:  "冒号格式",
	NetToolsFieldMACHuawei: "华为/H3C 格式",
	NetToolsFieldMACCisco:  "思科格式",
	NetToolsFieldMACType:   "地址属性",

	FileServerTabHTTP:   "HTTP 文件服务",
	FileServerTabTFTP:   "TFTP 服务器",
	TFTPTitle:           "TFTP 文件服务器",
	TFTPDescription:     "轻量 UDP TFTP 服务端（支持 RFC 1350 与 blksize/tsize 协商），用于交换机/路由器固件升级与配置备份。",
	TFTPStart:           "启动 TFTP",
	TFTPStop:            "停止 TFTP",
	TFTPPortHint:        "UDP 端口（标准为 69；部分系统监听 1024 以下端口可能需要管理员权限）",
	TFTPAllowUpload:     "允许设备上传 (WRQ)",
	TFTPAllowUploadHint: "允许网络设备将配置文件或日志上传到共享目录；关闭时目录只读。",
	TFTPCopyCommand:     "复制命令",
	TFTPCommandHintFmt:  "设备端示例：tftp %s get <文件名>",
	TFTPStartedFmt:      "TFTP 服务已监听在 %s",
	TFTPStopped:         "TFTP 服务已停止。",
	TFTPStopping:        "正在停止 TFTP 服务…",
	TFTPStartFailedFmt:  "无法启动 TFTP 服务：%v",
	TFTPStopFailedFmt:   "无法停止 TFTP 服务：%v",
	TFTPLastFileFmt:     "最近传输：%s",
	TFTPCopiedCommand:   "已复制 TFTP 示例命令。",

	FileServerWindowTitle:   "文件服务器",
	FileServerToolbarHint:   "文件服务器 (HTTP / TFTP)",
	FileServerOpenFolder:    "打开目录",
	FileServerRefreshFiles:  "刷新",
	FileServerFilesTitle:    "共享目录文件",
	FileServerFilesEmpty:    "目录为空或无法读取。",
	FileServerCopyURL:       "复制链接",
	FileServerCopyCmd:       "复制命令",
	FileServerCopiedItemFmt: "已复制：%s",
	FileServerLogTitle:      "实时传输日志",
	FileServerLogEmpty:      "暂无传输记录。",
	FileServerLogClear:      "清空",
	FileServerBgRunningHint: "关闭此窗口后，已启动的服务将继续在 Motty 后台运行。",
	FileServerColName:       "名称",
	FileServerColSize:       "大小",
	FileServerColModified:   "修改时间",
	FileServerColAction:     "操作",
}

var traditionalFork = ForkMessages{
	StatusBarRow:          "狀態列",
	StatusBarDescription:  "在終端機下方顯示一條狀態列，呈現目前工作階段的連線、模式與延遲。預設關閉。",
	StatusBarNoSession:    "無工作階段",
	StatusBarLogColorHint: "設備記錄著色",

	StatusBarConnecting:     "連線中…",
	StatusBarAuthenticating: "驗證中…",

	RailFoldHint:   "收起工具列",
	RailExpandHint: "展開工具列",

	CompactDensityRow:         "緊湊介面",
	CompactDensityDescription: "整體收緊間距與控制項尺寸，讓一個螢幕容納更多終端機。",
	CompactDensityStandard:    "標準",
	CompactDensityCompact:     "緊湊",

	CLIViewUser:             "使用者檢視",
	CLIViewPrivileged:       "特權檢視",
	CLIViewSystem:           "系統檢視",
	CLIViewConfig:           "設定檢視",
	QuickFacts:              "版本",
	QuickInterfaces:         "介面",
	QuickMAC:                "MAC",
	QuickARP:                "ARP",
	QuickRoutes:             "路由",
	QuickConfig:             "設定",
	QuickOpPlatformRequired: "尚未識別設備平台，請在主機設定中指定平台或等待自動識別。",
	QuickOpDisconnected:     "請先連線到設備後再執行快速指令。",

	CutoverGuardRow:         "割接高危指令攔截",
	CutoverGuardDescription: "人工貼上或廣播傳送高危/變更指令（如 reboot、reload、erase、rm -rf、undo 等）前彈出確認提示。",
	CutoverGuardTitle:       "偵測到高危指令",
	CutoverGuardPasteFmt:    "即將於 %s 貼上的內容包含高危指令：",
	CutoverGuardBroadFmt:    "即將於 %d 個已連線工作階段同步廣播高危指令：",
	CutoverGuardDanger:      "請確認目標設備與目前檢視無誤後再繼續。",
	CutoverGuardSend:        "確認傳送",
	CutoverGuardSendLocal:   "僅傳送目前視窗",

	NetToolsPill:           "網路工具",
	NetToolsTitle:          "離線網路工具箱",
	NetToolsDescription:    "子網/反遮罩計算器與 MAC OUI 廠商識別，純本地離線執行。",
	NetToolsSubnetTab:      "子網與反遮罩",
	NetToolsMACTab:         "MAC 與 OUI",
	NetToolsSubnetInput:    "IP / CIDR / 遮罩 / 反遮罩",
	NetToolsSubnetHint:     "支援 10.12.34.5/23、10.12.34.0 255.255.254.0、10.12.34.0 0.0.1.255 或 2001:db8::1/64",
	NetToolsMACInput:       "MAC 位址",
	NetToolsMACHint:        "支援 aa:bb:cc:dd:ee:ff、aabb-ccdd-eeff、aabb.ccdd.eeff 或 aabbccddeeff",
	NetToolsCopy:           "複製",
	NetToolsCopiedFmt:      "已複製 %s",
	NetToolsMenuSubnet:     "子網計算 (%s)",
	NetToolsMenuMACFmt:     "檢視 MAC %s（%s）",
	NetToolsInvalidSubnet:  "請輸入有效的 IPv4/IPv6 CIDR、IP+子網遮罩或 IP+反遮罩。",
	NetToolsInvalidMAC:     "請輸入有效的 48 位元 MAC 位址。",
	NetToolsUnknownVendor:  "未知廠商（內建 OUI 表未收錄）",
	NetToolsFieldNetwork:   "網路位址",
	NetToolsFieldMask:      "子網遮罩",
	NetToolsFieldWildcard:  "反遮罩",
	NetToolsFieldBroadcast: "廣播位址",
	NetToolsFieldRange:     "可用範圍",
	NetToolsFieldHosts:     "可用主機數",
	NetToolsFieldScope:     "位址類型",
	NetToolsFieldVendor:    "廠商 (OUI)",
	NetToolsFieldMACColon:  "冒號格式",
	NetToolsFieldMACHuawei: "華為/H3C 格式",
	NetToolsFieldMACCisco:  "思科格式",
	NetToolsFieldMACType:   "位址屬性",

	FileServerTabHTTP:   "HTTP 檔案服務",
	FileServerTabTFTP:   "TFTP 伺服器",
	TFTPTitle:           "TFTP 檔案伺服器",
	TFTPDescription:     "輕量 UDP TFTP 伺服器（支援 RFC 1350 與 blksize/tsize 協商），用於交換器/路由器韌體升級與設定備份。",
	TFTPStart:           "啟動 TFTP",
	TFTPStop:            "停止 TFTP",
	TFTPPortHint:        "UDP 連接埠（標準為 69；部分系統監聽 1024 以下連接埠可能需要管理員權限）",
	TFTPAllowUpload:     "允許設備上傳 (WRQ)",
	TFTPAllowUploadHint: "允許網路設備將設定檔或記錄上傳到共享資料夾；關閉時資料夾唯讀。",
	TFTPCopyCommand:     "複製指令",
	TFTPCommandHintFmt:  "設備端範例：tftp %s get <檔名>",
	TFTPStartedFmt:      "TFTP 服務已監聽在 %s",
	TFTPStopped:         "TFTP 服務已停止。",
	TFTPStopping:        "正在停止 TFTP 服務…",
	TFTPStartFailedFmt:  "無法啟動 TFTP 服務：%v",
	TFTPStopFailedFmt:   "無法停止 TFTP 服務：%v",
	TFTPLastFileFmt:     "最近傳輸：%s",
	TFTPCopiedCommand:   "已複製 TFTP 範例指令。",

	FileServerWindowTitle:   "檔案伺服器",
	FileServerToolbarHint:   "檔案伺服器 (HTTP / TFTP)",
	FileServerOpenFolder:    "開啟資料夾",
	FileServerRefreshFiles:  "重新整理",
	FileServerFilesTitle:    "共享資料夾檔案",
	FileServerFilesEmpty:    "資料夾為空或無法讀取。",
	FileServerCopyURL:       "複製連結",
	FileServerCopyCmd:       "複製指令",
	FileServerCopiedItemFmt: "已複製：%s",
	FileServerLogTitle:      "即時傳輸記錄",
	FileServerLogEmpty:      "尚無傳輸記錄。",
	FileServerLogClear:      "清空",
	FileServerBgRunningHint: "關閉此視窗後，已啟動的服務將繼續在 Motty 背景執行。",
	FileServerColName:       "名稱",
	FileServerColSize:       "大小",
	FileServerColModified:   "修改時間",
	FileServerColAction:     "操作",
}
