"use strict";
const fs = require("node:fs/promises");
const { existsSync, statSync } = require("node:fs");
const path = require("node:path");
const os = require("node:os");
const { WebContentsView, protocol, session } = require("electron");
const { PLUGIN_SCHEME, PAGE_CSP, pluginRoot, pluginOrigin, resolveEntry } = require("./pluginpagepath");
const { runtimeBase } = require("./runtimebase");
const { externalTarget } = require("./links");

// A plugin page is a whole document, not a card: it gets its own process, its
// own session partition, and its own origin. The host never hands it a token
// and never lets it navigate anywhere but its own scheme.
const PARTITION_PREFIX = "persist:plugin:";

// registerPluginScheme must run before the app is ready, so it is called at
// module load rather than from install(). Standard + secure gives the page an
// origin; supportFetchAPI lets its own `fetch('theme.json')` work.
function registerPluginScheme() {
  protocol.registerSchemesAsPrivileged([
    { scheme: PLUGIN_SCHEME, privileges: { standard: true, secure: true, supportFetchAPI: true, corsEnabled: false } },
  ]);
}

// pluginHome is where installed plugins live. It follows the kernel's own home
// resolution: an explicit REASONIX_HOME wins, Windows reads the roaming profile,
// and other systems keep the dotfile directory.
function tapdDownloadURL(raw) {
  try {
    const parsed = new URL(String(raw || ""));
    if (parsed.protocol !== "https:" && parsed.protocol !== "http:") return null;
    const host = parsed.hostname.toLowerCase();
    const tapd = host === "tapd.cn" || host.endsWith(".tapd.cn") || host.endsWith(".tapd.oa.com") || host.endsWith(".tapd.tencent.com");
    return tapd ? parsed.toString() : null;
  } catch {
    return null;
  }
}

function pluginHome() {
  const fromEnv = (process.env.REASONIX_HOME || "").trim();
  if (fromEnv) return fromEnv;
  if (process.platform === "win32") {
    const appData = (process.env.APPDATA || "").trim();
    if (appData) return path.join(appData, "reasonix");
    return path.join(os.homedir(), "AppData", "Roaming", "reasonix");
  }
  return path.join(os.homedir(), ".reasonix");
}

function installPluginPages({ ipcMain, fromWindow, rpc, secrets, download, browserOpen }) {
  protocol.handle(PLUGIN_SCHEME, (request) => servePage(request));
  const pages = new PluginPages({ fromWindow, rpc, secrets, download, browserOpen });
  ipcMain.handle("plugin-page:open", (event, plugin, entry, runtime) => pages.open(fromWindow(event), plugin, entry, runtime));
  ipcMain.handle("plugin-page:show", (event, id, rect) => pages.show(fromWindow(event), id, rect));
  ipcMain.handle("plugin-page:hide", (event, id) => pages.hide(fromWindow(event), id));
  ipcMain.handle("plugin-page:close", (event, id) => pages.close(id));
  // The page names a method on its own runtime; which plugin that is comes
  // from the sender, never from the page's own arguments.
  ipcMain.handle("plugin-page:rpc", (event, method, args) => pages.call(event.sender.id, method, args));
  ipcMain.handle("plugin-page:secrets", (event, operation, values) => pages.credentials(event.sender.id, operation, values));
  ipcMain.handle("plugin-page:download", (event, url, filename) => pages.download(event, url, filename));
  ipcMain.handle("plugin-page:open-browser", (event, url) => pages.openBrowser(event, url));
  return pages;
}

// servePage answers one request from a page. The body is the plugin's own file;
// the policy travels with it so the page cannot be loaded under a looser one.
async function servePage(request) {
  let url;
  try {
    url = new URL(request.url);
  } catch {
    return new Response("bad request", { status: 400 });
  }
  const name = url.hostname;
  const root = pluginRoot(pluginHome(), name);
  const resolved = resolveEntry(root, name, request.url);
  if (resolved.status !== 200) return new Response(resolved.reason || "refused", { status: resolved.status });
  try {
    const body = await fs.readFile(resolved.path);
    return new Response(body, {
      status: 200,
      headers: {
        "content-type": resolved.type,
        "content-security-policy": PAGE_CSP,
        "x-content-type-options": "nosniff",
        "cache-control": "no-store",
      },
    });
  } catch {
    return new Response("not found", { status: 404 });
  }
}

class PluginPages {
  constructor({ fromWindow, rpc, secrets, download, browserOpen }) {
    this.secrets = secrets;
    this.saveDownload = download;
    this.browserOpen = browserOpen;
    this.fromWindow = fromWindow;
    this.rpc = rpc || (async () => {
      throw new Error("this host has no plugin broker");
    });
    this.pages = new Map();
    this.byContents = new Map();
    this.seq = 0;
  }

  // open starts a page for one pane. runtime is that pane's runtime base, and
  // every call the page makes is addressed to it: a pane is never the only
  // one in the window, and a call that went to the hub's default runtime
  // would answer from, and send to, another pane's conversation.
  open(win, plugin, entry, runtime = "") {
    if (!win || win.isDestroyed()) return "";
    const origin = pluginOrigin(plugin);
    const target = `${origin}/${String(entry || "index.html").replace(/^\/+/, "")}`;
    let resolved;
    try {
      resolved = resolveEntry(pluginRoot(pluginHome(), plugin), plugin, target);
    } catch {
      return "";
    }
    // A view over a page the host cannot read is a white rectangle with no way
    // to say why. Answer no handle so the pane can show its own error.
    if (resolved.status !== 200 || !existsSync(resolved.path)) return "";
    const stamp = Math.trunc(statSync(resolved.path).mtimeMs);
    const loaded = `${target}${target.includes("?") ? "&" : "?"}v=${stamp}`;
    // protocol.handle on the default session does not serve a WebContentsView
    // in its own partition; the handler must live on that partition's session.
    const pageSession = session.fromPartition(PARTITION_PREFIX + plugin);
    if (!pageSession.protocol.isProtocolHandled(PLUGIN_SCHEME)) pageSession.protocol.handle(PLUGIN_SCHEME, servePage);
    const id = `plugin-page-${++this.seq}`;
    const view = new WebContentsView({
      webPreferences: {
        partition: PARTITION_PREFIX + plugin,
        // The preload is the page's only door out: it exposes reasonix.rpc and
        // nothing else, and it runs sandboxed like the page around it.
        preload: path.join(__dirname, "pluginpreload.js"),
        sandbox: true,
        contextIsolation: true,
        nodeIntegration: false,
        webviewTag: false,
        webSecurity: true,
        backgroundThrottling: false,
      },
    });
    const page = { id, plugin, view, win, visible: false, runtime: runtimeBase(runtime) };
    this.pages.set(id, page);
    const contents = view.webContents;
    this.byContents.set(contents.id, page);
    const report = (error) => {
      if (this.pages.has(id) && !win.isDestroyed()) win.webContents.send("plugin-page:load-state", { id, error });
    };
    // A link that would not open is told as a passing notice, never through
    // plugin-page:load-state: the page did load, and covering a working board
    // with a whole-frame "could not load" because one link was refused is a
    // worse report than the silence it replaces.
    const notice = (code, message) => {
      if (this.pages.has(id) && !win.isDestroyed()) win.webContents.send("plugin-page:notice", { id, code, message });
    };
    contents.on("did-fail-load", (_event, code, description, _url, isMainFrame) => {
      if (isMainFrame) report(description || String(code) || "页面加载失败");
    });
    contents.on("did-finish-load", () => report(""));
    // A page may move within its own origin and its own hash, nothing else. A
    // link past that origin is not a dead end: the host hands it to the built-in
    // browser the same way the page's own openBrowser call does, so a plugin
    // needs no click handler of its own for its links to work.
    const own = (to) => typeof to === "string" && (to === origin || to.startsWith(origin + "/"));
    // The page's own webContents is the sender: openBrowser re-checks that the
    // host created it and that the link is http(s). A refusal is not reported
    // through plugin-page:load-state, which draws a whole-page failure over a
    // page that loaded fine; it goes to the notice channel so the window can say
    // which failure it was — no engine, no browser, a refused address.
    const leave = (to) => {
      this.openBrowser({ sender: contents }, to).catch((err) => {
        notice(err && err.code ? err.code : "browser.open_failed", err && err.message ? err.message : "无法打开链接");
      });
    };
    contents.on("will-navigate", (event, to) => {
      if (own(to)) return;
      event.preventDefault();
      leave(to);
    });
    contents.on("will-redirect", (event, to) => {
      if (own(to)) return;
      event.preventDefault();
      leave(to);
    });
    contents.setWindowOpenHandler(({ url: to }) => {
      // A popup stays gone either way; one past the origin still reaches the
      // browser the same way a clicked link does, and one inside it is nothing
      // the built-in browser has to open.
      if (!own(to)) leave(to);
      return { action: "deny" };
    });
    contents.session.setPermissionRequestHandler((_wc, _permission, callback) => callback(false));
    contents.session.setPermissionCheckHandler(() => false);
    // Closing the view closes the process; a page that crashes leaves no frame.
    contents.on("destroyed", () => {
      this.pages.delete(id);
      this.byContents.delete(contents.id);
      win.contentView.removeChildView(view);
    });
    win.contentView.addChildView(view);
    view.setVisible(false);
    contents.loadURL(loaded).catch((err) => {
      report(err && err.message ? err.message : "页面加载失败");
    });
    return id;
  }

  show(win, id, rect) {
    const page = this.pages.get(id);
    if (!page || page.win !== win || win.isDestroyed()) return false;
    const r = rect || {};
    page.view.setBounds({
      x: Math.round(Number(r.x) || 0),
      y: Math.round(Number(r.y) || 0),
      width: Math.max(0, Math.round(Number(r.width) || 0)),
      height: Math.max(0, Math.round(Number(r.height) || 0)),
    });
    page.view.setVisible(true);
    page.visible = true;
    return true;
  }

  hide(win, id) {
    const page = this.pages.get(id);
    if (!page) return false;
    page.view.setVisible(false);
    page.visible = false;
    return true;
  }

  close(id) {
    const page = this.pages.get(id);
    if (!page) return false;
    this.pages.delete(id);
    const contents = page.view.webContents;
    if (!contents.isDestroyed()) this.byContents.delete(contents.id);
    if (!contents.isDestroyed()) contents.close();
    if (!page.win.isDestroyed()) page.win.contentView.removeChildView(page.view);
    return true;
  }

  // call answers one page's broker call, addressed to the runtime of the pane
  // that opened it. A sender the host did not create has no plugin, and
  // therefore no runtime to reach.
  async credentials(contentsId, operation, values) {
    const page = this.byContents.get(contentsId);
    if (!page || !this.secrets || !["status", "save"].includes(operation)) throw new Error("无法访问插件配置");
    if (operation === "save" && (!values || typeof values !== "object" || Array.isArray(values) || Object.keys(values).length > 16 ||
      !Object.entries(values).every(([k, v]) => /^[A-Z][A-Z0-9_]{0,63}$/.test(k) && typeof v === "string" && Buffer.byteLength(v) <= 8192))) throw new Error("配置格式无效");
    try { return await this.secrets(page.plugin, operation, values, page.runtime); }
    catch { throw new Error("无法读取或保存插件配置，请检查宿主版本与插件权限"); }
  }

  async download(event, url, filename) {
    const page = this.byContents.get(event.sender.id);
    if (!page || !this.saveDownload) throw new Error("无法下载附件");
    const link = tapdDownloadURL(url);
    if (!link) throw new Error("附件下载链接无效");
    const name = String(filename || "附件").replace(/[\\/:*?"<>|]/g, "_").slice(0, 180) || "附件";
    return this.saveDownload(event, link, name);
  }

  // openBrowser is the page's only way to ask for navigation outside its own
  // origin. The sender must be a view this host created, and the URL goes
  // through the same http(s)-only check as every other platform link opener.
  async openBrowser(event, raw) {
    const page = this.byContents.get(event && event.sender && event.sender.id);
    if (!page || !this.browserOpen) throw new Error("无法打开链接");
    const link = externalTarget(raw);
    if (!link) throw new Error("链接无效");
    return this.browserOpen(event, link);
  }

  async call(contentsId, method, args) {
    const page = this.byContents.get(contentsId);
    if (!page) throw new Error("this page is not served by the host");
    const name = String(method || "").trim();
    if (!name) throw new Error("a call needs a method");
    return this.rpc(page.plugin, name, args ?? null, page.runtime);
  }

  // closeAll runs when the window goes away or the app quits: a page must not
  // outlive the frame that showed it.
  closeAll() {
    for (const id of [...this.pages.keys()]) this.close(id);
  }
}

module.exports = { registerPluginScheme, installPluginPages, servePage, PluginPages, pluginHome, runtimeBase, tapdDownloadURL };
