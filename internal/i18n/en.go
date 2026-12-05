package i18n

// en maps the Chinese messages (format strings) to English. Keep the fmt
// verbs in the same order. TestEveryMessageTranslated checks coverage.
var en = map[string]string{
	// daemon status
	"配置文件不存在：%s。请在设置页填写，或复制 meowflix.example.yaml": "Config file not found: %s. Fill it in on the settings page, or copy meowflix.example.yaml",
	"新配置无效，仍在使用之前的配置：%s": "The new config is invalid; still using the previous one: %s",
	"%s（%s 后重试）":           "%s (retrying in %s)",
	"%s":                    "%s",
	"设置页已关闭（配置 ui.enabled: false）": "the settings page is disabled (ui.enabled: false)",
	"设置页启动失败：%s":         "Settings page failed to start: %s",
	"托盘图标将在程序重启后显示。":     "The tray icon appears after MeowFlixEmby restarts.",

	// tray
	"启动中":        "Starting",
	"运行中":        "Running",
	"连接失败，稍后重试":  "Connection failed, retrying",
	"配置有误，请打开设置": "Config error, open the settings",
	"已停止":        "Stopped",
	" · 正在更新":    " · Updating",
	" · 更新已安装，空闲时重启": " · Update installed, restarting when idle",
	" · 发现新版本 %s":   " · New version %s available",
	" · 已是最新版本":     " · Up to date",
	"打开设置":         "Open settings",
	"安装新版本":        "Install new version",
	"安装新版本 %s":     "Install version %s",
	"检查更新":         "Check for updates",
	"重新加载配置":       "Reload config",
	"打开日志":         "Open log",
	"退出":           "Quit",

	// start methods
	"已安装 Windows 服务。开机自启和服务二选一，请先卸载服务": "The Windows service is installed. Use autostart or the service, not both; uninstall the service first",
	"已添加开机自启：登录 Windows 后在后台自动运行（无控制台窗口）。":   "Autostart added: runs in the background after you sign in to Windows (no console window).",
	"已移除开机自启。": "Autostart removed.",
	"已在桌面创建快捷方式「MeowFlixEmby」：双击打开设置页（未运行时会先启动）。": "Created the desktop shortcut \"MeowFlixEmby\": double-click it to open the settings page (starts the program first if needed).",
	"已删除桌面快捷方式。":           "Desktop shortcut deleted.",
	"当前已经以 Windows 服务运行":   "Already running as a Windows service",
	"Windows 服务已安装":        "The Windows service is already installed",
	"Windows 服务尚未安装":       "The Windows service is not installed",
	"已取消：需要管理员权限才能安装或启动服务": "Cancelled: installing or starting the service needs admin rights",
	"已取消：需要管理员权限":          "Cancelled: admin rights are needed",
	"Windows 服务已启动。":       "Windows service started. ",
	"已安装并启动 Windows 服务（开机自动运行，无需登录）。": "Windows service installed and started (runs at boot, no login needed). ",
	"开机自启已移除（与服务二选一）。":                "Autostart removed (use one or the other). ",
	"当前进程即将退出，设置页会在服务就绪后重新打开。":        "This process exits now; the settings page reopens when the service is ready.",
	"服务正在卸载，MeowFlixEmby 即将停止。之后双击 meowflix.exe 可以普通方式运行，或在设置中添加开机自启。": "Uninstalling the service; MeowFlixEmby stops now. Afterwards double-click meowflix.exe to run it normally, or add autostart in the settings.",
	"服务即将停止，设置页会断开。双击 meowflix.exe 可重新打开（会以普通方式运行）。":                       "The service stops now and the settings page disconnects. Double-click meowflix.exe to open it again (it then runs normally).",
	"Windows 服务已卸载。": "Windows service uninstalled.",
	"Windows 服务已停止。": "Windows service stopped.",

	// instance / double-click
	"设置页不可用": "the settings page is unavailable",
	"MeowFlix 已在运行（PID %d），但%s":         "MeowFlixEmby is already running (PID %d), but %s",
	"MeowFlix 已在运行（PID %d），但无法连接设置页：%s": "MeowFlixEmby is already running (PID %d), but its settings page cannot be reached: %s",
	"MeowFlixEmby 没有在运行":                 "MeowFlixEmby is not running",
	"MeowFlixEmby 没有在 45 秒内启动，请检查服务状态或日志": "MeowFlixEmby did not start within 45 seconds; check the service status or the log",

	// library
	"尚未连接到媒体服务器（检查服务器设置，或稍后重试）": "Not connected to the media server (check the server settings, or try again shortly)",
	"继续观看":     "Continue watching",
	"接下来":      "Next up",
	"最新 · %s":  "Latest · %s",
	"没有可播放的剧集": "No playable episodes",
}
