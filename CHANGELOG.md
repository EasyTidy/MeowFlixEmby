# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 规范。

## [Unreleased]

### 设置页、托盘、热加载与自动更新

#### Added
- **本地设置页**（`internal/ui`）：入口只有双击 `meowflix.exe` 和托盘菜单；直接输入地址只显示提示页
  （一次性登录链接 + 会话 Cookie）。双击时若已有实例运行（任意启动方式，含服务），
  经 `internal/instance`（配置同目录 `.meowflix-instance.json` + 启动密钥）只打开其设置页，
  否则按原方式启动并打开设置页。表单编辑全部配置，
  另有 YAML 原文编辑；保存前校验，表单保存保留配置文件注释（`config.Save` 基于 yaml.Node 合并）。
  只监听回环地址，校验 Host（防 DNS rebinding）与 Origin / Sec-Fetch-Site / JSON
  Content-Type（防其他网页 CSRF）。新配置段 `ui`。
- **配置热加载**（`internal/daemon`）：每秒检查配置文件，变更稳定后自动应用。
  `log`/`ui`/`tray`/`update` 改动即时生效；其余改动重建投放会话，正在播放时延后到播放结束。
  新配置无效时保留旧配置；配置缺失/无效时不再退出，设置页保持可用。
  会话异常退出时按 10s → 5min 退避重试。
- **系统托盘**（`internal/tray`，Windows，基于 `fyne.io/systray`）：打开设置、
  检查更新 / 安装新版本、重新加载配置、打开日志、退出。新配置段 `tray`，默认关闭（与加入托盘前一致）。
- **自动更新**（`internal/update`）：查询 GitHub Release（支持四段版本号如 `v1.0.2.0725`），
  下载本平台压缩包，按 `SHA256SUMS.txt` 校验，试运行 `-version` 后替换可执行文件并重启。
  `update.mirror` 支持前缀或 `{url}` 模板形式的下载镜像；API 不可用时经
  `releases/latest` 跳转获取版本。开发版只提示不安装。新配置段 `update`。
- **Logo 与图标样式**：四种样式 `classic`（经典，默认）/ `screen`（屏幕猫）/ `line`（线条）/
  `night`（夜猫），由 `tray.icon` 或设置页选择，托盘图标与设置页图标即时切换。
  图标由 `go run ./tools/genlogo` 生成（SDF 渲染）：托盘 ICO、设置页 PNG、`assets/logo*.png`
  及预览图 `assets/logo-styles.png`。

#### Changed
- 控制台与服务模式改由 `internal/daemon` 统一托管；`playback.Controller` 新增 `Active()`，
  `app.App` 新增 `Playing()`，`App.Run` 会等指令消费者退出（播放器已停止）后再返回。

### M6 — 打包、服务化与 FFI

#### Added
- **Windows 服务**：`meowflix -service install|uninstall|start|stop|status|run`，
  基于 `golang.org/x/sys/windows/svc`。自动启动 + 失败自动重启（5s/5s/30s），
  由 SCM 启动时自动检测并进入服务模式。封装脚本 `deploy/windows/install-service.ps1`。
- **Windows 开机启动项**（免管理员）`deploy/windows/setup-autostart.ps1`：
  注册到 HKCU Run，运行在交互桌面会话，默认经 .vbs 隐藏控制台窗口；
  与服务方式二选一。前台运行始终可用（无需安装任何一种）。
- **自启模板**：systemd 用户级 unit（`deploy/systemd/meowflix.service`）、
  macOS launchd LaunchAgent（`deploy/launchd/com.easytidy.meowflix.plist`）。
- **`.vscode/settings.json`**：为 gopls 启用 CGO_ENABLED=1，消除 cgo 文件
  （`api/ffi`）中 `C.*` 符号的"undefined"误报。
- **GitHub Actions 发行流程** `.github/workflows/release.yml`：推送 `v*` 标签触发，
  跨平台构建可执行文件（6 组 OS×arch）+ 原生构建 FFI 共享库（win/linux/mac）+
  SHA256 校验和，自动发布 GitHub Release（`-` 标签标记为 prerelease）。
- **跨平台构建脚本** `scripts/build.sh`：支持 `host` / `all`（windows/linux/darwin ×
  amd64/arm64），产物在 `dist/`，通过 `-ldflags` 注入版本/commit/构建时间。
- **`-version` 标志**：打印版本、commit 与构建时间。
- **FFI c-shared 库**（`api/ffi`）：导出 `MeowflixStart` / `MeowflixStop` /
  `MeowflixIsRunning` / `MeowflixVersion` / `MeowflixLastError` /
  `MeowflixSetEventCallback` / `MeowflixFreeString`，生命周期事件以 JSON 回调交付。
  构建脚本 `scripts/build-shared.sh`，事件 schema 见 `api/ffi/EVENTS.md`。
- **文件日志**：`log.file` 配置项，控制台/服务两种启动路径共用；服务无控制台时写文件。

### M5 — 端到端闭环与直连网盘

#### Added
- 播放编排（`pkg/playback`）：resolver 决策 → 拉起播放器 → 周期回传进度 →
  遥控（暂停/快进/Seek/停止/音量/字幕/音轨）与 ≥90% 自动连播下一集。
- openlist（AList 兼容）直连网盘策略：`/api/fs/get` 取 `raw_url`；
  优先级 本地挂载磁盘（校验文件存在）→ openlist → HTTP Direct Stream 兜底。
- 播放器驱动扩展：VLC（HTTP 接口）、PotPlayer / generic（仅拉起）、
  MPC-HC（WebUI 命令 + 进度）。

### M3–M4 — 遥控会话与 mpv

#### Added
- Emby/Jellyfin WebSocket 遥控会话（`pkg/mediaserver/emby/websocket.go`），
  网页端 "Play On" 投放本机；GeneralCommand / Playstate / Play 指令解码。
- mpv JSON IPC 驱动（Windows 命名管道 / Unix socket），
  Emby 绝对流索引 → mpv track-list ff-index 映射。

### M0–M2 — 基础设施

#### Added
- 配置加载与校验（`internal/config`）、结构化日志（log/slog）。
- Emby 客户端：鉴权、能力上报、进度回传接口。
- 项目分层与接口隔离（URLBuilder / Reporter / Server），纯函数 resolver。
