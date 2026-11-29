"use strict";

// Field schema. type: text | password | number | bool | select | lines | maps | bypath | exe
const SECTIONS = [
  { title: "媒体服务器", fields: [
    { path: "server.type", label: "类型", type: "select", options: ["emby", "jellyfin"] },
    { path: "server.address", label: "服务器地址", type: "text", hint: "必须以 http:// 或 https:// 开头" },
    { path: "server.username", label: "用户名", type: "text" },
    { path: "server.password", label: "密码", type: "password" },
    { path: "server.api_key", label: "API Key", type: "password", hint: "可选。只填 API Key 时无法作为投放目标，建议用用户名+密码" },
    { path: "server.device_name", label: "设备名", type: "text", hint: "在网页「播放到」列表中显示的名字" },
    { path: "server.skip_tls_verify", label: "跳过证书校验", type: "bool", hint: "仅自签名证书时开启" },
  ]},
  { title: "播放器", fields: [
    { path: "players.default", label: "默认播放器", type: "select", options: ["mpv", "vlc", "mpc-hc", "potplayer", "generic"],
      hint: "mpv 支持全部遥控；vlc / mpc-hc 支持大部分；potplayer / generic 仅启动+停止" },
    { path: "players.fullscreen", label: "全屏启动", type: "bool" },
    { path: "players.exe", label: "可执行文件路径", type: "exe", keys: ["mpv", "vlc", "mpc-hc", "potplayer", "generic"] },
    { path: "players.by_path", label: "按路径选择播放器", type: "bypath", hint: "媒体路径包含任一关键字时使用指定播放器，关键字用逗号分隔" },
  ]},
  { title: "播放策略", fields: [
    { path: "playback.path_maps", label: "路径映射", type: "maps", src: "服务器路径前缀", dst: "本地路径前缀", hint: "NAS 已挂载到本机时，把服务器路径换成本地路径直接读盘" },
    { path: "playback.path_check", label: "校验本地文件存在", type: "bool" },
    { path: "playback.force_disk_prefixes", label: "强制本地磁盘前缀", type: "lines", hint: "每行一个" },
    { path: "playback.direct_url_hosts", label: "直连 URL 域名", type: "lines", hint: "strm/http 源命中这些关键字时，播放器直连该 URL。每行一个" },
    { path: "playback.one_instance", label: "播放器单实例", type: "bool" },
  ]},
  { title: "openlist 网盘直连", fields: [
    { path: "openlist.host", label: "openlist 地址", type: "text", hint: "留空关闭。例：http://192.168.31.10:5255" },
    { path: "openlist.token", label: "Token", type: "password" },
    { path: "openlist.path_maps", label: "路径映射", type: "maps", src: "服务器路径前缀", dst: "openlist 路径前缀（可空）", allowEmptyDst: true },
  ]},
  { title: "字幕与版本偏好", fields: [
    { path: "subtitle.priority", label: "字幕关键字优先级", type: "lines", hint: "越靠前越优先，每行一个" },
    { path: "version.prefer", label: "多版本关键字优先级", type: "lines", hint: "越靠前越优先，每行一个" },
  ]},
  { title: "界面与托盘", fields: [
    { path: "ui.theme", label: "界面风格", type: "select", options: ["auto", "light", "dark"],
      labels: { auto: "跟随系统", light: "明亮", dark: "暗色" }, hint: "右上角 ◐ 按钮可在本窗口临时切换" },
    { path: "tray.enabled", label: "显示托盘图标", type: "bool", hint: "仅 Windows。以服务方式运行时不显示" },
    { path: "tray.icon", label: "图标样式", type: "icon", hint: "托盘图标和本页图标，保存后立即切换",
      options: [["classic", "经典"], ["screen", "屏幕猫"], ["line", "线条"], ["night", "夜猫"]] },
    { path: "ui.enabled", label: "启用设置页", type: "bool", hint: "关闭后只能编辑配置文件来修改设置" },
    { path: "ui.listen", label: "设置页监听地址", type: "text", hint: "只能是本机回环地址，如 127.0.0.1:18096" },
  ]},
  { title: "自动更新", fields: [
    { path: "update.enabled", label: "定期检查更新", type: "bool" },
    { path: "update.auto_install", label: "自动安装", type: "bool", hint: "发现新版本后自动下载安装，空闲时重启" },
    { path: "update.interval_hours", label: "检查间隔（小时）", type: "number", min: 1 },
    { path: "update.prerelease", label: "包含预发布版本", type: "bool" },
    { path: "update.mirror", label: "下载镜像", type: "text",
      hint: "GitHub 加速前缀，如 https://ghfast.top/ ；也可用含 {url} 的模板。留空直连 GitHub。下载内容始终校验 SHA256" },
    { path: "update.repo", label: "仓库", type: "text", hint: "owner/name" },
    { path: "update.api_base", label: "API 地址", type: "text", hint: "默认 https://api.github.com ，可换成兼容的代理" },
  ]},
  { title: "日志", fields: [
    { path: "log.level", label: "级别", type: "select", options: ["debug", "info", "warn", "error"] },
    { path: "log.file", label: "日志文件", type: "text", hint: "留空输出到控制台" },
  ]},
];

const $ = (sel) => document.querySelector(sel);
let loaded = null;   // config as last loaded from the server
let envKeys = [];

function get(obj, path) {
  return path.split(".").reduce((o, k) => (o == null ? undefined : o[k]), obj);
}
function set(obj, path, val) {
  const keys = path.split(".");
  let o = obj;
  for (const k of keys.slice(0, -1)) o = o[k] ??= {};
  o[keys.at(-1)] = val;
}
function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v !== undefined && v !== null && v !== false) e.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children) if (c != null) e.append(c);
  return e;
}

async function api(method, url, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(url, opts);
  if (res.status === 401) {
    location.reload(); // session expired: show the "open from the program" page
    throw new Error("会话已过期");
  }
  const text = await res.text();
  let data;
  try { data = JSON.parse(text); } catch { data = { error: text }; }
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

// ---- inputs -----------------------------------------------------------------

function rowsEditor(container, rows, makeRow) {
  const list = el("div", { class: "rows" });
  const add = (r) => {
    const parts = makeRow(r);
    const row = el("div", { class: "rowitem" }, ...parts,
      el("button", { type: "button", class: "small", title: "删除", onclick: () => row.remove() }, "✕"));
    list.append(row);
  };
  (rows || []).forEach(add);
  container.append(list, el("button", { type: "button", class: "small", onclick: () => add(null) }, "+ 添加"));
  return list;
}

function renderField(f, cfg) {
  const id = "f-" + f.path.replace(/\./g, "-");
  const val = get(cfg, f.path);
  const wrap = el("div", { class: "field" }, el("label", { for: id }, f.label));
  const box = el("div");
  let read;

  switch (f.type) {
    case "text":
    case "number": {
      const input = el("input", { id, type: f.type, min: f.min, value: val ?? "" });
      box.append(input);
      read = () => (f.type === "number" ? Number(input.value) : input.value.trim());
      break;
    }
    case "password": {
      const input = el("input", { id, type: "password", value: val ?? "" });
      const toggle = el("button", { type: "button", class: "small", onclick: () => {
        input.type = input.type === "password" ? "text" : "password";
      } }, "显示");
      box.append(el("div", { class: "pw" }, input, toggle));
      read = () => input.value;
      break;
    }
    case "bool": {
      const input = el("input", { id, type: "checkbox", checked: !!val });
      box.append(input);
      read = () => input.checked;
      break;
    }
    case "select": {
      const opts = [...f.options];
      if (val && !opts.includes(val)) opts.push(val);
      const input = el("select", { id }, ...opts.map((o) => el("option", { value: o, selected: o === val }, f.labels?.[o] ?? o)));
      box.append(input);
      read = () => input.value;
      break;
    }
    case "lines": {
      const input = el("textarea", { id, rows: 3 });
      input.value = (val || []).join("\n");
      box.append(input);
      read = () => input.value.split("\n").map((s) => s.trim()).filter(Boolean);
      break;
    }
    case "maps": {
      const list = rowsEditor(box, val, (r) => [
        el("input", { type: "text", placeholder: f.src, value: r?.src ?? "", "data-k": "src" }),
        el("input", { type: "text", placeholder: f.dst, value: r?.dst ?? "", "data-k": "dst" }),
      ]);
      read = () => [...list.children].map((row) => ({
        src: row.querySelector("[data-k=src]").value.trim(),
        dst: row.querySelector("[data-k=dst]").value.trim(),
      })).filter((m) => m.src || m.dst);
      break;
    }
    case "bypath": {
      const players = SECTIONS[1].fields[0].options;
      const list = rowsEditor(box, val, (r) => [
        el("select", { "data-k": "player" },
          ...players.map((p) => el("option", { value: p, selected: p === (r?.player ?? "vlc") }, p))),
        el("input", { type: "text", placeholder: ".iso, __bdmv", value: (r?.match || []).join(", "), "data-k": "match" }),
      ]);
      read = () => [...list.children].map((row) => ({
        player: row.querySelector("[data-k=player]").value,
        match: row.querySelector("[data-k=match]").value.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      })).filter((r) => r.match.length);
      break;
    }
    case "icon": {
      const current = val || f.options[0][0];
      const group = el("div", { class: "icon-picker", role: "radiogroup", id });
      for (const [name, text] of f.options) {
        group.append(el("label", { class: "icon-option" },
          el("input", { type: "radio", name: id, value: name, checked: name === current }),
          el("img", { src: `icons/${name}.png`, alt: "", width: 56, height: 56 }),
          el("span", {}, text)));
      }
      box.append(group);
      read = () => group.querySelector("input:checked")?.value || current;
      break;
    }
    case "exe": {
      const exe = val || {};
      const keys = [...f.keys, ...Object.keys(exe).filter((k) => !f.keys.includes(k))];
      const inputs = {};
      for (const k of keys) {
        inputs[k] = el("input", { type: "text", value: exe[k] ?? "", placeholder: "完整路径，例如 C:\\Green\\mpv\\mpv.exe" });
        box.append(el("div", { class: "rowitem" }, el("span", { class: "muted" }, k), inputs[k]));
      }
      read = () => {
        const out = {};
        for (const [k, input] of Object.entries(inputs)) if (input.value.trim()) out[k] = input.value.trim();
        return out;
      };
      break;
    }
  }
  wrap.append(box);
  if (f.hint) wrap.append(el("div", { class: "hint" }, f.hint));
  if (envKeys.includes(f.path)) {
    wrap.append(el("div", { class: "env" }, "当前由环境变量覆盖；这里保存的是配置文件中的值"));
  }
  return { path: f.path, read, node: wrap };
}

let readers = [];

function renderForm(cfg) {
  const fields = $("#fields");
  fields.replaceChildren();
  readers = [];
  for (const sec of SECTIONS) {
    const fs = el("fieldset", {}, el("legend", {}, sec.title));
    for (const f of sec.fields) {
      const r = renderField(f, cfg);
      readers.push(r);
      fs.append(r.node);
    }
    fields.append(fs);
  }
}

function collect() {
  // Start from the loaded document so fields the form doesn't show survive.
  const cfg = structuredClone(loaded);
  for (const r of readers) set(cfg, r.path, r.read());
  return cfg;
}

// ---- status -----------------------------------------------------------------

const STATE_TEXT = {
  starting: "启动中", running: "运行中", retrying: "连接失败，稍后重试",
  config_error: "配置有误", stopped: "已停止",
};

function renderStatus(s) {
  envKeys = s.env_overrides || [];
  const badge = $("#state");
  badge.className = "badge " + s.state;
  badge.textContent = (STATE_TEXT[s.state] || s.state) + (s.playing ? " · 播放中" : "");
  $("#version").textContent = s.version + (s.commit && s.commit !== "none" ? ` (${s.commit})` : "");
  $("#cfg-path").textContent = s.config_path;
  if (s.icon) {
    const src = `icons/${s.icon}.png`;
    if ($("#logo").getAttribute("src") !== src) {
      $("#logo").src = src;
      $("#favicon").href = src;
    }
  }

  const msg = $("#status-msg");
  msg.className = s.error ? "err" : "";
  msg.textContent = s.error || "";
  const notes = [...(s.notes || [])];
  if (s.pending_reload) notes.push("配置已更新，将在当前播放结束后生效。");
  if (s.pending_restart) notes.push("新版本已安装，将在当前播放结束后重启。");
  $("#status-notes").replaceChildren(...notes.map((n) => el("li", {}, n)));
  renderUpdate(s);
  window.meowTheme?.setConfigured(s.theme);
  window.onStatus?.(s);
}

function renderUpdate(s) {
  const u = s.update;
  const info = $("#update-info");
  const install = $("#btn-install");
  const link = $("#release-link");
  const notes = $("#release-notes");
  install.hidden = true;
  link.hidden = true;
  notes.hidden = true;
  info.className = "muted";
  if (s.updating) {
    info.textContent = "正在下载并安装更新…";
  } else if (s.update_error) {
    info.className = "err";
    info.textContent = "检查/安装更新失败：" + s.update_error;
  } else if (!u) {
    info.textContent = "尚未检查。";
  } else if (u.available) {
    info.className = "";
    info.textContent = `发现新版本 ${u.latest}（当前 ${u.current}）` + (u.reason ? `。${u.reason}` : "");
    install.hidden = !u.installable || s.pending_restart;
  } else {
    info.textContent = `已是最新版本（${u.current}，最新发布 ${u.latest}）` + (u.reason ? `。${u.reason}` : "");
  }
  if (u?.page_url) {
    link.href = u.page_url;
    link.hidden = false;
  }
  if (u?.available && u.notes) {
    notes.querySelector("pre").textContent = u.notes;
    notes.hidden = false;
  }
}

async function refreshStatus() {
  try {
    renderStatus(await api("GET", "api/status"));
  } catch (e) {
    $("#state").className = "badge stopped";
    $("#state").textContent = "无法连接";
  }
}

async function loadConfig() {
  const doc = await api("GET", "api/config");
  loaded = doc.config;
  const pe = $("#parse-error");
  pe.hidden = !doc.parse_error;
  pe.textContent = doc.parse_error
    ? "配置文件无法解析，表单显示的是默认值。请在「YAML 编辑」中修正：\n" + doc.parse_error : "";
  if (!doc.exists) {
    pe.hidden = false;
    pe.textContent = "还没有配置文件。填写下面的设置并保存即可创建。";
  }
  renderForm(loaded);
}

function flash(target, text, ok) {
  target.className = ok ? "ok" : "err";
  target.textContent = text;
  if (ok) setTimeout(() => { if (target.textContent === text) target.textContent = ""; }, 4000);
}

async function busy(btn, fn) {
  btn.disabled = true;
  try { await fn(); } finally { btn.disabled = false; }
}

// ---- wiring -----------------------------------------------------------------

document.addEventListener("DOMContentLoaded", async () => {
  for (const b of document.querySelectorAll(".tabs button")) {
    b.addEventListener("click", async () => {
      document.querySelectorAll(".tabs button").forEach((x) => x.classList.toggle("active", x === b));
      $("#form").hidden = b.dataset.tab !== "form";
      $("#yaml").hidden = b.dataset.tab !== "yaml";
      if (b.dataset.tab === "yaml") await loadYAML();
      else await loadConfig();
    });
  }

  $("#form").addEventListener("submit", (ev) => {
    ev.preventDefault();
    const btn = ev.submitter || $("#form button[type=submit]");
    busy(btn, async () => {
      try {
        const s = await api("PUT", "api/config", collect());
        renderStatus(s);
        await loadConfig();
        window.meowTheme?.clearOverride();
        flash($("#save-msg"), "已保存。", true);
      } catch (e) {
        flash($("#save-msg"), "保存失败：" + e.message, false);
      }
    });
  });
  $("#btn-reset").addEventListener("click", () => renderForm(loaded));

  $("#btn-yaml-reload").addEventListener("click", loadYAML);
  $("#btn-yaml-save").addEventListener("click", (ev) => busy(ev.target, async () => {
    try {
      renderStatus(await api("PUT", "api/config/raw", { yaml: $("#yaml-text").value }));
      flash($("#yaml-msg"), "已保存。", true);
    } catch (e) {
      flash($("#yaml-msg"), "保存失败：" + e.message, false);
    }
  }));

  $("#btn-check").addEventListener("click", (ev) => busy(ev.target, async () => {
    try { renderStatus(await api("POST", "api/update/check", {})); } catch { await refreshStatus(); }
  }));
  $("#btn-install").addEventListener("click", (ev) => {
    if (!confirm("下载并安装新版本？安装后程序会自动重启（正在播放时会等播放结束）。")) return;
    busy(ev.target, async () => {
      const poll = setInterval(refreshStatus, 1500);
      try { renderStatus(await api("POST", "api/update/install", {})); } catch { await refreshStatus(); }
      finally { clearInterval(poll); }
    });
  });

  $("#theme-toggle").addEventListener("click", () => window.meowTheme.toggle());
  await refreshStatus();
  await loadConfig();
  await loadInstall();
  setInterval(refreshStatus, 5000);
});

// ---- start methods (Windows) ------------------------------------------------

const SERVICE_STATE = {
  running: "运行中", stopped: "已停止", "start-pending": "正在启动", "stop-pending": "正在停止",
};

async function loadInstall() {
  let st;
  try { st = await api("GET", "api/install"); } catch { return; }
  renderInstall(st);
}

function renderInstall(st) {
  const card = $("#install-card");
  card.hidden = !st.supported;
  if (!st.supported) return;
  $("#install-current").textContent = st.running_as_service
    ? "当前以 Windows 服务运行（开机即运行，无需登录；服务模式下没有托盘图标）。"
    : "当前以普通进程运行（双击 meowflix.exe / 2-启动.bat 前台运行，或开机自启在后台运行）。开机自启与 Windows 服务二选一。";

  const row = (title, state, desc, buttons) => el("div", { class: "install-row" },
    el("div", {}, el("b", {}, title), " ", el("span", { class: "pill" }, state), el("div", { class: "muted small" }, desc)),
    el("div", { class: "row-actions" }, ...buttons));
  const btn = (text, action, opts = {}) => el("button", {
    type: "button", class: opts.primary ? "primary" : "", disabled: opts.disabled,
    title: opts.title, onclick: (ev) => doInstall(ev.target, action, opts.confirm),
  }, text);

  const a = st.autostart, sv = st.service, sc = st.shortcut;
  const rows = [];
  rows.push(row("开机自启",
    a.installed ? (a.points_here ? "已开启" : "已开启（指向其他位置）") : "未开启",
    "登录 Windows 后自动在后台运行，不显示控制台窗口。无需管理员权限。",
    a.installed
      ? [btn("关闭", "autostart-uninstall", { disabled: st.running_as_service,
          confirm: a.points_here ? "" : "这条开机自启指向另一处安装：\n" + a.command + "\n确定移除？" })]
      : [btn("开启", "autostart-install", { primary: true, disabled: st.running_as_service || sv.installed,
          title: sv.installed ? "已安装 Windows 服务，二者择一" : "" })]));
  const svcButtons = [];
  if (!sv.installed) {
    svcButtons.push(btn("安装并启动", "service-install", { primary: true, disabled: st.running_as_service,
      confirm: "将弹出管理员权限确认。安装后服务会接替当前进程运行，设置页会自动重新打开。继续？" }));
  } else {
    if (sv.state === "running") {
      svcButtons.push(btn("停止", "service-stop", { confirm: "停止 Windows 服务？" }));
    } else if (!st.running_as_service) {
      svcButtons.push(btn("启动", "service-start", { primary: true, confirm: "将弹出管理员权限确认，服务会接替当前进程运行。继续？" }));
    }
    svcButtons.push(btn("卸载", "service-uninstall", { confirm: "卸载 Windows 服务？" + (st.running_as_service ? "MeowFlixEmby 会随之停止。" : "") }));
  }
  rows.push(row("Windows 服务",
    sv.installed ? (SERVICE_STATE[sv.state] || sv.state) + (sv.points_here ? "" : "（指向其他位置）") : "未安装",
    "开机即运行，无需登录；适合常开的电脑。安装/启动/卸载需要管理员权限（会弹出 UAC 确认）。",
    svcButtons));
  rows.push(row("桌面快捷方式",
    sc.exists ? "已创建" : "未创建",
    "双击快捷方式打开本页；MeowFlixEmby 未运行时会先启动。" + (st.running_as_service ? "（服务模式下创建在公共桌面）" : ""),
    sc.exists ? [btn("删除", "shortcut-remove")] : [btn("创建", "shortcut-create", { primary: true })]));
  $("#install-rows").replaceChildren(...rows);
}

async function doInstall(button, action, confirmText) {
  if (confirmText && !confirm(confirmText)) return;
  await busy(button, async () => {
    try {
      const res = await api("POST", "api/install", { action });
      flash($("#install-msg"), res.message, true);
      renderInstall(res.status);
    } catch (e) {
      flash($("#install-msg"), e.message, false);
      await loadInstall();
    }
  });
}

async function loadYAML() {
  try {
    $("#yaml-text").value = (await api("GET", "api/config/raw")).yaml;
  } catch (e) {
    flash($("#yaml-msg"), "读取失败：" + e.message, false);
  }
}
