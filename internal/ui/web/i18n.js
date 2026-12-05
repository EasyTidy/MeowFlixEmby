"use strict";
// Page language (Chinese / English). The Chinese text is the key: t() returns
// it unchanged in Chinese and looks it up in EN otherwise, so a missing
// translation shows Chinese instead of nothing. Loaded synchronously in
// <head> so every script can call t() while it builds the page.
//
// The language comes from a per-window override (header button), else the
// configured ui.language (cached from the last status), else the system.
// Changing it reloads the page, because labels are built once at load.
(function () {
  const OVERRIDE = "meowflix-lang";
  const CONFIGURED = "meowflix-lang-config";

  function normalize(v) {
    v = String(v || "").toLowerCase();
    if (v.startsWith("zh")) return "zh";
    if (v.startsWith("en")) return "en";
    return (navigator.language || "zh").toLowerCase().startsWith("zh") ? "zh" : "en";
  }
  function pick() {
    return normalize(localStorage.getItem(OVERRIDE) || localStorage.getItem(CONFIGURED) || "auto");
  }
  const lang = pick();
  document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";

  const EN = {};

  // t translates a Chinese key; {0}, {1}, ... are replaced by args.
  window.t = function (zh, ...args) {
    let s = lang === "en" && EN[zh] !== undefined ? EN[zh] : zh;
    args.forEach((a, i) => { s = s.split("{" + i + "}").join(String(a)); });
    return s;
  };

  window.meowLang = {
    current: lang,
    EN,
    // setConfigured is called with ui.language from each status.
    setConfigured(v) {
      if (!v) return;
      const before = pick();
      localStorage.setItem(CONFIGURED, v);
      if (pick() !== before) location.reload();
    },
    // toggle switches zh <-> en for this window and reloads.
    toggle() {
      const next = lang === "zh" ? "en" : "zh";
      const base = normalize(localStorage.getItem(CONFIGURED) || "auto");
      if (next === base) localStorage.removeItem(OVERRIDE); else localStorage.setItem(OVERRIDE, next);
      location.reload();
    },
    // clearOverride drops the header choice after ui.language is saved.
    clearOverride() {
      if (localStorage.getItem(OVERRIDE) !== null) {
        localStorage.removeItem(OVERRIDE);
        if (pick() !== lang) location.reload();
      }
    },
  };

  // Translate the static markup (index.html, the locked page): text nodes
  // and placeholder / title / aria-label attributes whose text is a key.
  function translateDOM(root) {
    if (lang === "zh") return;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const raw = n.nodeValue, key = raw.trim();
      if (key && EN[key] !== undefined) n.nodeValue = raw.replace(key, EN[key]);
    }
    for (const el of root.querySelectorAll("[placeholder],[title],[aria-label]")) {
      for (const a of ["placeholder", "title", "aria-label"]) {
        const v = el.getAttribute(a);
        if (v && EN[v] !== undefined) el.setAttribute(a, EN[v]);
      }
    }
    if (EN[document.title] !== undefined) document.title = EN[document.title];
  }
  document.addEventListener("DOMContentLoaded", () => translateDOM(document.body));
})();

Object.assign(window.meowLang.EN, {
  // ---- header, navigation, static markup ----
  "向左翻页": "Scroll left", "向右翻页": "Scroll right",
  "主页": "Home", "电影": "Movies", "剧集": "TV Shows", "设置": "Settings", "搜索": "Search",
  "搜索电影、剧集…": "Search movies, shows…",
  "切换明亮 / 暗色": "Switch light / dark", "切换语言": "Switch language",
  "正在本机播放": "Playing on this PC",
  "上一集": "Previous", "暂停 / 继续": "Pause / resume", "停止": "Stop", "下一集": "Next",
  "版本": "Version", "· 配置文件：": "· Config file:", "运行方式": "Start methods",
  "更新": "Updates", "尚未检查。": "Not checked yet.", "检查更新": "Check for updates",
  "立即更新": "Update now", "发布页": "Release page", "更新说明": "Release notes",
  "YAML 编辑": "YAML editor", "撤销修改": "Discard changes", "保存并应用": "Save and apply",
  "直接编辑配置文件原文（保留注释）。保存前会校验，校验不通过不会写入。":
    "Edit the config file as text (comments are kept). It is validated before saving and never written if invalid.",
  "重新读取": "Reload",
  "请从程序打开设置页": "Open the settings page from the program", "MeowFlix 设置": "MeowFlix Settings",
  "双击 meowflix.exe，或在托盘图标菜单中选择「打开设置」。": "Double-click meowflix.exe, or choose \"Open settings\" in the tray icon menu.",
  "为了安全，设置页不能通过直接输入地址访问。打开的链接只能使用一次。":
    "For security, the settings page cannot be opened by typing its address. Each link works only once.",

  // ---- status ----
  "启动中": "Starting", "运行中": "Running", "连接失败，稍后重试": "Connection failed, retrying",
  "配置有误": "Config error", "已停止": "Stopped", " · 播放中": " · Playing", "无法连接": "Unreachable",
  "配置已更新，将在当前播放结束后生效。": "Config updated; it applies when the current playback ends.",
  "新版本已安装，将在当前播放结束后重启。": "Update installed; restarting when the current playback ends.",
  "正在下载并安装更新…": "Downloading and installing the update…",
  "检查/安装更新失败：": "Update check / install failed: ",
  "发现新版本 {0}（当前 {1}）": "New version {0} available (current {1})",
  "已是最新版本（{0}，最新发布 {1}）": "Up to date ({0}; latest release {1})",
  "。": ". ",
  "下载并安装新版本？安装后程序会自动重启（正在播放时会等播放结束）。":
    "Download and install the new version? MeowFlix restarts afterwards (after the current playback, if any).",
  "会话已过期": "Session expired",

  // ---- settings form: sections ----
  "媒体服务器": "Media server", "播放器": "Players", "播放策略": "Playback",
  "openlist 网盘直连": "openlist cloud direct link", "字幕与版本偏好": "Subtitle & version preferences",
  "界面与托盘": "Interface & tray", "自动更新": "Auto update", "日志": "Logging",
});
Object.assign(window.meowLang.EN, {
  // ---- settings form: fields ----
  "类型": "Type", "服务器地址": "Server address", "必须以 http:// 或 https:// 开头": "Must start with http:// or https://",
  "用户名": "Username", "密码": "Password", "显示": "Show",
  "可选。只填 API Key 时无法作为投放目标，建议用用户名+密码":
    "Optional. With only an API key this PC cannot be a cast target; use username + password.",
  "设备名": "Device name", "在网页「播放到」列表中显示的名字": "Name shown in the web client's \"Play On\" list",
  "跳过证书校验": "Skip TLS verification", "仅自签名证书时开启": "Only for self-signed certificates",
  "默认播放器": "Default player",
  "mpv 支持全部遥控；vlc / mpc-hc 支持大部分；potplayer / generic 仅启动+停止":
    "mpv supports every remote control; vlc / mpc-hc most of them; potplayer / generic only start + stop",
  "全屏启动": "Start fullscreen", "可执行文件路径": "Player executables",
  "完整路径，例如 C:\\Green\\mpv\\mpv.exe": "Full path, e.g. C:\\Green\\mpv\\mpv.exe",
  "按路径选择播放器": "Player by path",
  "媒体路径包含任一关键字时使用指定播放器，关键字用逗号分隔": "Use this player when the media path contains any keyword (comma-separated)",
  "+ 添加": "+ Add", "路径映射": "Path mapping",
  "服务器路径前缀": "Server path prefix", "本地路径前缀": "Local path prefix",
  "NAS 已挂载到本机时，把服务器路径换成本地路径直接读盘": "When the NAS is mounted on this PC, map server paths to local paths and read from disk",
  "校验本地文件存在": "Check that local files exist", "强制本地磁盘前缀": "Force local disk prefixes",
  "每行一个": "One per line", "直连 URL 域名": "Direct URL hosts",
  "strm/http 源命中这些关键字时，播放器直连该 URL。每行一个": "For strm/http sources matching these keywords, the player opens the URL directly. One per line",
  "播放器单实例": "Single player instance",
  "openlist 地址": "openlist address", "留空关闭。例：http://192.168.31.10:5255": "Leave empty to disable. e.g. http://192.168.31.10:5255",
  "openlist 路径前缀（可空）": "openlist path prefix (may be empty)",
  "字幕关键字优先级": "Subtitle keyword priority", "多版本关键字优先级": "Version keyword priority",
  "越靠前越优先，每行一个": "Higher lines win. One per line",
  "界面风格": "Theme", "跟随系统": "Follow system", "明亮": "Light", "暗色": "Dark",
  "右上角 ◐ 按钮可在本窗口临时切换": "The ◐ button at the top right switches it for this window",
  "界面语言": "Language", "中文": "中文 (Chinese)", "右上角 文/A 按钮可在本窗口临时切换": "The 文/A button at the top right switches it for this window",
  "显示托盘图标": "Show tray icon", "仅 Windows。以服务方式运行时不显示": "Windows only. Not shown when running as a service",
  "图标样式": "Icon style", "托盘图标和本页图标，保存后立即切换": "Tray and page icon; switches as soon as you save",
  "经典": "Classic", "屏幕猫": "Screen cat", "线条": "Line", "夜猫": "Night cat",
  "启用设置页": "Enable settings page", "关闭后只能编辑配置文件来修改设置": "When off, settings can only be changed in the config file",
  "设置页监听地址": "Settings page address", "只能是本机回环地址，如 127.0.0.1:18096": "Loopback addresses only, e.g. 127.0.0.1:18096",
  "定期检查更新": "Check for updates periodically", "自动安装": "Install automatically",
  "发现新版本后自动下载安装，空闲时重启": "Download and install new versions automatically; restart when idle",
  "检查间隔（小时）": "Check interval (hours)", "包含预发布版本": "Include pre-releases", "下载镜像": "Download mirror",
  "GitHub 加速前缀，如 https://ghfast.top/ ；也可用含 {url} 的模板。留空直连 GitHub。下载内容始终校验 SHA256":
    "GitHub proxy prefix such as https://ghfast.top/, or a template containing {url}. Empty downloads from GitHub directly. Downloads are always SHA256-verified",
  "仓库": "Repository", "API 地址": "API address",
  "默认 https://api.github.com ，可换成兼容的代理": "Default https://api.github.com; any compatible proxy works",
  "级别": "Level", "日志文件": "Log file", "留空输出到控制台": "Empty logs to the console",
  "当前由环境变量覆盖；这里保存的是配置文件中的值": "Currently overridden by an environment variable; this saves the config file value",
  "还没有配置文件。填写下面的设置并保存即可创建。": "No config file yet. Fill in the settings below and save to create it.",
  "配置文件无法解析，表单显示的是默认值。请在「YAML 编辑」中修正：\n": "The config file cannot be parsed; the form shows defaults. Fix it in the YAML editor:\n",
  "已保存。": "Saved.", "保存失败：": "Save failed: ", "读取失败：": "Read failed: ",
});
Object.assign(window.meowLang.EN, {
  // ---- start methods ----
  "当前以 Windows 服务运行（开机即运行，无需登录；服务模式下没有托盘图标）。":
    "Running as a Windows service (starts at boot without login; no tray icon in service mode).",
  "当前以普通进程运行（双击 meowflix.exe / 2-启动.bat 前台运行，或开机自启在后台运行）。开机自启与 Windows 服务二选一。":
    "Running as a normal process (double-clicked meowflix.exe / 2-启动.bat in the foreground, or autostart in the background). Use autostart or the Windows service, not both.",
  "开机自启": "Autostart", "已开启": "On", "已开启（指向其他位置）": "On (points to another install)", "未开启": "Off",
  "登录 Windows 后自动在后台运行，不显示控制台窗口。无需管理员权限。":
    "Runs in the background after you sign in to Windows, without a console window. No admin rights needed.",
  "开启": "Turn on", "关闭": "Turn off",
  "这条开机自启指向另一处安装：\n": "This autostart entry points to another install:\n", "\n确定移除？": "\nRemove it?",
  "已安装 Windows 服务，二者择一": "The Windows service is installed; use one or the other",
  "Windows 服务": "Windows service", "未安装": "Not installed", "（指向其他位置）": " (points to another install)",
  "正在启动": "Starting", "正在停止": "Stopping",
  "开机即运行，无需登录；适合常开的电脑。安装/启动/卸载需要管理员权限（会弹出 UAC 确认）。":
    "Runs at boot without login; good for always-on PCs. Install / start / uninstall need admin rights (UAC prompt).",
  "安装并启动": "Install and start", "启动": "Start", "卸载": "Uninstall",
  "将弹出管理员权限确认。安装后服务会接替当前进程运行，设置页会自动重新打开。继续？":
    "A UAC prompt will appear. The service then takes over from this process and the settings page reopens. Continue?",
  "将弹出管理员权限确认，服务会接替当前进程运行。继续？": "A UAC prompt will appear and the service takes over from this process. Continue?",
  "停止 Windows 服务？": "Stop the Windows service?", "卸载 Windows 服务？": "Uninstall the Windows service?",
  "MeowFlix 会随之停止。": " MeowFlix stops with it.",
  "桌面快捷方式": "Desktop shortcut", "已创建": "Created", "未创建": "Not created", "创建": "Create", "删除": "Delete",
  "双击快捷方式打开本页；MeowFlix 未运行时会先启动。": "Double-click it to open this page; MeowFlix starts first if it is not running.",
  "（服务模式下创建在公共桌面）": " (created on the public desktop in service mode)",

  // ---- library ----
  "正在加载媒体库…": "Loading the library…", "正在加载…": "Loading…", "加载失败：": "Load failed: ",
  "无法读取媒体库。": "Cannot read the library.", "前往设置检查服务器连接": "Check the server connection in Settings",
  "媒体库里还没有电影或剧集。": "The library has no movies or shows yet.",
  "查看全部 ›": "See all ›", "全部媒体库": "All libraries", "媒体库": "Library", "排序": "Sort",
  "最新添加": "Recently added", "最新上映": "Newest releases", "名称": "Name", "评分最高": "Top rated", "年份": "Year",
  "共 {0} 部": "{0} titles", "共 {0} 项": "{0} items", "加载更多": "Load more",
  "输入关键字搜索电影和剧集。": "Type a keyword to search movies and shows.", "搜索中…": "Searching…",
  "没有找到「{0}」相关的内容。": "Nothing found for \"{0}\".", "搜索：{0}": "Search: {0}",
  "▶ 播放": "▶ Play", "▶ 继续播放（{0}）": "▶ Resume ({0})", "从头播放": "Play from start", "详情": "Details",
  "{0} 小时 {1} 分钟": "{0} h {1} min", "{0} 分钟": "{0} min", "已完结": "Ended", "连载中": "Continuing",
  " · {0} 集未看": " · {0} unwatched", "✓ 已看": "✓ Watched", "看到 ": "At ",
  "演职人员": "Cast", "出品：": "Studios: ", "播放": "Play",
  "已在本机播放器中开始播放": "Started playing in the local player", "播放失败：": "Playback failed: ",
  "第 {0}/{1} 项 · ": "Item {0}/{1} · ",
});
