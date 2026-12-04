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
    setWindowOpenHandler() {}
    loadURL() {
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
