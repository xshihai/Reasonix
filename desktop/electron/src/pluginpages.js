"use strict";
const fs = require("node:fs/promises");
const path = require("node:path");
const os = require("node:os");
const { WebContentsView, protocol } = require("electron");
const { PLUGIN_SCHEME, PAGE_CSP, pluginRoot, pluginOrigin, resolveEntry } = require("./pluginpagepath");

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

// pluginHome is where installed plugins live. An explicit REASONIX_HOME wins so
// a second install and a test both point at their own tree.
function pluginHome() {
  const fromEnv = (process.env.REASONIX_HOME || "").trim();
  return fromEnv || path.join(os.homedir(), ".reasonix");
}

function installPluginPages({ ipcMain, fromWindow, rpc }) {
  protocol.handle(PLUGIN_SCHEME, (request) => servePage(request));
  const pages = new PluginPages({ fromWindow, rpc });
  ipcMain.handle("plugin-page:open", (event, plugin, entry) => pages.open(fromWindow(event), plugin, entry));
  ipcMain.handle("plugin-page:show", (event, id, rect) => pages.show(fromWindow(event), id, rect));
  ipcMain.handle("plugin-page:hide", (event, id) => pages.hide(fromWindow(event), id));
  ipcMain.handle("plugin-page:close", (event, id) => pages.close(id));
  // The page names a method on its own runtime; which plugin that is comes
  // from the sender, never from the page's own arguments.
  ipcMain.handle("plugin-page:rpc", (event, method, args) => pages.call(event.sender.id, method, args));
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
  constructor({ fromWindow, rpc }) {
    this.fromWindow = fromWindow;
    this.rpc = rpc || (async () => {
      throw new Error("this host has no plugin broker");
    });
    this.pages = new Map();
    this.byContents = new Map();
    this.seq = 0;
  }

  open(win, plugin, entry) {
    if (!win || win.isDestroyed()) return "";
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
    const page = { id, plugin, view, win, visible: false };
    this.pages.set(id, page);
    const contents = view.webContents;
    this.byContents.set(contents.id, page);
    const origin = pluginOrigin(plugin);
    // A page may move within its own origin and its own hash, nothing else: an
    // external link opens in the system browser only after the user asks.
    const own = (to) => typeof to === "string" && (to === origin || to.startsWith(origin + "/"));
    contents.on("will-navigate", (event, to) => {
      if (!own(to)) event.preventDefault();
    });
    contents.on("will-redirect", (event, to) => {
      if (!own(to)) event.preventDefault();
    });
    contents.setWindowOpenHandler(() => ({ action: "deny" }));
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
    contents.loadURL(`${origin}/${String(entry || "index.html").replace(/^\/+/, "")}`).catch(() => {});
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

  // call answers one page's broker call. A sender the host did not create has
  // no plugin, and therefore no runtime to reach.
  async call(contentsId, method, args) {
    const page = this.byContents.get(contentsId);
    if (!page) throw new Error("this page is not served by the host");
    const name = String(method || "").trim();
    if (!name) throw new Error("a call needs a method");
    return this.rpc(page.plugin, name, args ?? null);
  }

  // closeAll runs when the window goes away or the app quits: a page must not
  // outlive the frame that showed it.
  closeAll() {
    for (const id of [...this.pages.keys()]) this.close(id);
  }
}

module.exports = { registerPluginScheme, installPluginPages, servePage, PluginPages, pluginHome };
