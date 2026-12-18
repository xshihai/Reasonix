import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import http from "node:http";
import Module from "node:module";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const require = createRequire(import.meta.url);

const PLUGIN_HOME = fs.mkdtempSync(path.join(os.tmpdir(), "reasonix-plugin-home-"));
fs.mkdirSync(path.join(PLUGIN_HOME, "plugins", "tapd", "web"), { recursive: true });
fs.writeFileSync(path.join(PLUGIN_HOME, "plugins", "tapd", "index.html"), "<!doctype html><title>Board</title>");
process.env.REASONIX_HOME = PLUGIN_HOME;

// pluginpages.js needs the two constructors a real shell has. Anything that
// opens a page here gets a view whose webContents report back to the page.
function installElectronStub() {
  const load = Module._load;
  let contentsSeq = 0;
  const sessions = new Map();
  class FakeProtocol {
    constructor() { this.handled = new Set(); }
    isProtocolHandled(scheme) { return this.handled.has(scheme); }
    handle(scheme) { this.handled.add(scheme); }
  }
  const sessionFor = (name) => {
    if (!sessions.has(name)) sessions.set(name, {
      protocol: new FakeProtocol(),
      setPermissionRequestHandler() {},
      setPermissionCheckHandler() {},
    });
    return sessions.get(name);
  };
  class FakeContents {
    constructor() {
      this.id = ++contentsSeq;
      this.handlers = new Map();
      this.session = {
        setPermissionRequestHandler() {},
        setPermissionCheckHandler() {},
      };
    }
    on(name, fn) {
      this.handlers.set(name, fn);
    }
    emit(name, ...args) {
      this.handlers.get(name)?.(...args);
    }
    setWindowOpenHandler(fn) {
      this.windowOpen = fn;
    }
    loadURL(url) {
      this.loaded = url;
      return Promise.resolve();
    }
    close() {}
    get isDestroyed() {
      return false;
    }
  }
  class FakeView {
    constructor() {
      this.webContents = new FakeContents();
      this.bounds = null;
      this.shown = null;
    }
    setBounds(rect) {
      this.bounds = rect;
    }
    setVisible(on) {
      this.shown = on;
    }
  }
  Module._load = function (request, ...rest) {
    return request === "electron" ? {
      WebContentsView: FakeView,
      protocol: { handle() {}, registerSchemesAsPrivileged() {} },
      session: { fromPartition: sessionFor },
    } : load(request, ...rest);
  };
  return sessions;
}

const sessions = installElectronStub();

const window = (messages = []) => ({
  isDestroyed: () => false,
  contentView: { addChildView() {}, removeChildView() {} },
  webContents: { send: (channel, payload) => messages.push([channel, payload]) },
});

function opened(rpc, runtime, win = window()) {
  const { PluginPages } = require("../src/pluginpages.js");
  const pages = new PluginPages({ fromWindow: () => null, rpc });
  const id = pages.open(win, "tapd", "index.html", runtime);
  const page = pages.pages.get(id);
  return { pages, id, contentsId: page.view.webContents.id, view: page.view };
}

test("plugin pages load with a file version so a reinstall cannot be cached", () => {
  const { view } = opened(recording(() => {}));
  assert.match(view.webContents.loaded, /\?v=\d+$/);
});

// recording answers every call with answered, after writing it down.
function recording(calls, answered) {
  return async (...args) => {
    calls.push(args);
    return answered ?? null;
  };
}

test("plugin home follows the kernel's platform default when REASONIX_HOME is unset", () => {
  const path = require("node:path");
  const os = require("node:os");
  const saved = { home: process.env.REASONIX_HOME, appData: process.env.APPDATA };
  try {
    delete process.env.REASONIX_HOME;
    if (process.platform === "win32") {
      process.env.APPDATA = "C:\\Users\\someone\\AppData\\Roaming";
      const { pluginHome } = require("../src/pluginpages.js");
      assert.equal(pluginHome(), path.join(process.env.APPDATA, "reasonix"));
    } else {
      assert.equal(require("../src/pluginpages.js").pluginHome(), path.join(os.homedir(), ".reasonix"));
    }
  } finally {
    if (saved.home === undefined) delete process.env.REASONIX_HOME; else process.env.REASONIX_HOME = saved.home;
    if (saved.appData === undefined) delete process.env.APPDATA; else process.env.APPDATA = saved.appData;
  }
});

test("a page whose entry is not on disk answers no handle instead of a blank view", () => {
  const { PluginPages } = require("../src/pluginpages.js");
  const pages = new PluginPages({ fromWindow: () => null, rpc: async () => null });
  assert.equal(pages.open(window(), "missing-plugin", "index.html"), "");
});

test("a page's calls reach the runtime of the pane that opened it", async () => {
  const calls = [];
  const { pages, contentsId } = opened(recording(calls, { ok: true }), "/rt/r2");
  assert.deepEqual(await pages.call(contentsId, "tapd.stories", { id: 1 }), { ok: true });
  assert.deepEqual(calls, [["tapd", "tapd.stories", { id: 1 }, "/rt/r2"]]);
});

test("a failed main-frame load is reported to the pane instead of leaving a blank view", () => {
  const messages = [];
  const { id, view } = opened(recording(() => {}), "/rt/r2", window(messages));
  view.webContents.emit("did-fail-load", {}, -6, "文件不存在", "reasonix-plugin://tapd/web/index.html", true);
  assert.deepEqual(messages, [["plugin-page:load-state", { id, error: "文件不存在" }]]);
});

test("a page's own partition answers the plugin scheme", () => {
  opened(recording(() => {}));
  assert.equal(sessions.get("persist:plugin:tapd")?.protocol.isProtocolHandled("reasonix-plugin"), true);
});

test("a page opened without a runtime keeps the default route", async () => {
  const calls = [];
  const { pages, contentsId } = opened(recording(calls));
  await pages.call(contentsId, "tapd.stories", null);
  assert.deepEqual(calls, [["tapd", "tapd.stories", null, ""]]);
});

test("a runtime the renderer invented never becomes part of a call", async () => {
  const calls = [];
  const { pages } = opened(recording(calls), "/rt/r2");
  for (const runtime of ["/rt/../secrets", "/rt/r2/../../x", "http://evil.invalid/rt/r2", "/rt/ r2", "/rt/r2?x=1", "/rt/R2", 42, null]) {
    const id = pages.open(window(), "tapd", "index.html", runtime);
    await pages.call(pages.pages.get(id).view.webContents.id, "tapd.stories", null);
  }
  assert.equal(calls.length, 8, `calls: ${calls.length}`);
  for (const call of calls) assert.equal(call[3], "", `a runtime escaped into a call: ${JSON.stringify(call[3])}`);
});

test("secret calls bind plugin identity to the sender and reject invalid input", async () => {
  const seen = [];
  const { pages, contentsId } = opened(async () => null, "/rt/r2");
  pages.secrets = async (...args) => { seen.push(args); return { keys: ["PASSWORD"] }; };
  assert.deepEqual(await pages.credentials(contentsId, "save", { PASSWORD: "secret" }), { keys: ["PASSWORD"] });
  assert.deepEqual(seen, [["tapd", "save", { PASSWORD: "secret" }, "/rt/r2"]]);
  await assert.rejects(pages.credentials(-1, "save", { PASSWORD: "secret" }));
  await assert.rejects(pages.credentials(contentsId, "save", { PASSWORD: 123 }));
  await assert.rejects(pages.credentials(contentsId, "delete", {}));
  assert.equal(seen.length, 1);
});

test("the broker call is addressed to the pane's runtime and nowhere else", async () => {
  const seen = [];
  const server = http.createServer((req, res) => {
    seen.push(`${req.method} ${req.url}`);
    req.resume();
    req.on("end", () => {
      res.setHeader("content-type", "application/json");
      res.end(JSON.stringify({ result: { answered: req.url } }));
    });
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  try {
    const { StudioHost } = require("../src/hostclient.js");
    const client = new StudioHost(`http://127.0.0.1:${server.address().port}`, "the-launch-credential");
    assert.deepEqual(await client.pluginRPC("tapd", "tapd.stories", { id: 1 }, "/rt/r2"), { answered: "/rt/r2/plugins/tapd/rpc" });
    assert.deepEqual(await client.pluginRPC("tapd", "tapd.stories", { id: 1 }), { answered: "/plugins/tapd/rpc" });
    await client.pluginRPC("tapd", "tapd.stories", { id: 1 }, "/rt/../secrets");
    assert.deepEqual(seen, [
      "POST /rt/r2/plugins/tapd/rpc",
      "POST /plugins/tapd/rpc",
      "POST /plugins/tapd/rpc",
    ]);
  } finally {
    server.close();
  }
});

// A refusal is the one answer a page has to be able to read. The kernel sends a
// structured Reason now; a proxy or a half-open kernel may still send prose. The
// old code parsed the body as JSON and threw the parsed text away on failure, so
// a 502 reached the page as "call refused (502)" with nothing to act on.
test("a refused broker call carries the kernel's reason, JSON or not", async () => {
  const server = http.createServer((req, res) => {
    req.resume();
    req.on("end", () => {
      const coded = req.url.includes("coded");
      res.statusCode = 502;
      if (coded) {
        res.setHeader("content-type", "application/json");
        res.end(JSON.stringify({ code: "rpc.upstream", error: "请配置 TAPD_API_USER" }));
      } else {
        res.setHeader("content-type", "text/plain");
        res.end("the runtime is not serving this plugin");
      }
    });
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  try {
    const { StudioHost } = require("../src/hostclient.js");
    const client = new StudioHost(`http://127.0.0.1:${server.address().port}`, "the-launch-credential");
    // A structured Reason: the message reaches the page, not a bare status.
    await assert.rejects(client.pluginRPC("coded", "tapd.work", { page: 1 }), (err) => err.message.includes("请配置 TAPD_API_USER"));
    // Prose that is not JSON is kept verbatim: a sentence still beats a number.
    await assert.rejects(client.pluginRPC("tapd", "tapd.work", { page: 1 }), (err) => err.message === "the runtime is not serving this plugin");
  } finally {
    server.close();
  }
});

test("plugin attachment downloads are confined to TAPD hosts", async () => {
  installElectronStub();
  const { tapdDownloadURL } = require("../src/pluginpages.js");
  assert.equal(tapdDownloadURL("https://file.tapd.cn/tmp/x"), "https://file.tapd.cn/tmp/x");
  assert.equal(tapdDownloadURL("http://file.tapd.oa.com/tmp/x?salt=1"), "http://file.tapd.oa.com/tmp/x?salt=1");
  assert.equal(tapdDownloadURL("https://evil.example.com/x"), null);
  assert.equal(tapdDownloadURL("javascript:alert(1)"), null);
});

test("plugin downloads are handed to the host save callback", async () => {
  installElectronStub();
  const { PluginPages } = require("../src/pluginpages.js");
  const seen = [];
  const pages = new PluginPages({ fromWindow: () => null, rpc: async () => null,
    download: async (_event, url, name) => { seen.push([url, name]); return "D:\\saved.pdf"; } });
  const id = pages.open(window(), "tapd", "index.html");
  const contentsId = pages.pages.get(id).view.webContents.id;
  assert.equal(await pages.download({ sender: { id: contentsId } }, "https://file.tapd.cn/a.pdf", "a/b.pdf"), "D:\\saved.pdf");
  assert.deepEqual(seen, [["https://file.tapd.cn/a.pdf", "a_b.pdf"]]);
});

test("plugin page links reach the built-in browser only after validation", async () => {
  installElectronStub();
  const { PluginPages } = require("../src/pluginpages.js");
  const seen = [];
  const pages = new PluginPages({ fromWindow: () => null, rpc: async () => null,
    browserOpen: async (_event, url) => { seen.push(url); return { id: "tab-1" }; } });
  const id = pages.open(window(), "tapd", "index.html");
  const contentsId = pages.pages.get(id).view.webContents.id;
  const event = { sender: { id: contentsId } };
  assert.deepEqual(await pages.openBrowser(event, "https://www.tapd.cn/123"), { id: "tab-1" });
  assert.deepEqual(seen, ["https://www.tapd.cn/123"]);
  await assert.rejects(pages.openBrowser(event, "javascript:alert(1)"));
  await assert.rejects(pages.openBrowser({ sender: { id: -1 } }, "https://www.tapd.cn/123"));
});

test("a link past the page's own origin goes to the built-in browser, not into a dead end", async () => {
  installElectronStub();
  const { PluginPages } = require("../src/pluginpages.js");
  const seen = [];
  const messages = [];
  const pages = new PluginPages({ fromWindow: () => null, rpc: async () => null,
    browserOpen: async (_event, url) => { seen.push(url); return { id: "tab-1" }; } });
  const id = pages.open(window(messages), "tapd", "index.html");
  const view = pages.pages.get(id).view;
  const contents = view.webContents;
  const nav = contents.handlers.get("will-navigate");
  const redir = contents.handlers.get("will-redirect");
  let prevented = 0;
  const event = { preventDefault: () => prevented++ };

  // Inside its own origin the page still moves itself: nothing is prevented and
  // nothing is handed to the browser.
  nav(event, "reasonix-plugin://tapd/other.html");
  assert.deepEqual(seen, [], "a link inside the page's own origin is no handoff");
  assert.equal(prevented, 0);

  nav(event, "https://www.tapd.cn/123");
  assert.equal(prevented, 1, "the in-window navigation is stopped before it goes anywhere");
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(seen, ["https://www.tapd.cn/123"], "the link lands in the built-in browser");

  redir(event, "https://other.example/x");
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(seen, ["https://www.tapd.cn/123", "https://other.example/x"]);

  // A scheme that is no page is refused rather than silently opened. The refusal
  // reaches the window as a passing notice, never as a page load failure: a load
  // failure would cover a working page with an error panel because one of its
  // links was not a page.
  nav(event, "javascript:alert(1)");
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(seen.length, 2, "a non-http link never reaches the browser");
  assert.ok(!messages.some(([ch]) => ch === "plugin-page:load-state"), "a refused link is not a page load failure");
  const notices = messages.filter(([ch]) => ch === "plugin-page:notice");
  assert.equal(notices.length, 1, "the refused link is reported once, as a notice");
  assert.equal(notices[0][1].code, "browser.open_failed");
  assert.ok(notices[0][1].message, "the notice says why");
});

test("a popup past the origin reaches the browser, one inside it does not", async () => {
  installElectronStub();
  const { PluginPages } = require("../src/pluginpages.js");
  const seen = [];
  const pages = new PluginPages({ fromWindow: () => null, rpc: async () => null,
    browserOpen: async (_event, url) => { seen.push(url); return { id: "tab-1" }; } });
  const id = pages.open(window(), "tapd", "index.html");
  const contents = pages.pages.get(id).view.webContents;

  assert.deepEqual(contents.windowOpen({ url: "https://www.tapd.cn/issue/9" }), { action: "deny" });
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(seen, ["https://www.tapd.cn/issue/9"]);
  assert.deepEqual(contents.windowOpen({ url: "reasonix-plugin://tapd/inner.html" }), { action: "deny" });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(seen.length, 1, "a popup inside the page's own origin opens nothing");
});
