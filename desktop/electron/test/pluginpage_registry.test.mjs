import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import Module from "node:module";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const require = createRequire(import.meta.url);
const home = fs.mkdtempSync(path.join(os.tmpdir(), "reasonix-plugin-registry-"));
const legacy = path.join(home, "plugins", "tapd");
const installed = path.join(home, "plugins", ".tapd.staging-42");
for (const root of [legacy, installed]) {
  fs.mkdirSync(path.join(root, "web"), { recursive: true });
}
fs.writeFileSync(path.join(legacy, "web/index.html"), "legacy page");
fs.writeFileSync(path.join(installed, "web/index.html"), "installed settings page");
fs.writeFileSync(path.join(home, "plugin-packages.json"), JSON.stringify({
  version: 1,
  plugins: [{ name: "tapd", root: "plugins/.tapd.staging-42", enabled: true }],
}));
process.env.REASONIX_HOME = home;

const load = Module._load;
Module._load = function (request, ...rest) {
  return request === "electron" ? {
    WebContentsView: class {},
    protocol: { handle() {}, registerSchemesAsPrivileged() {} },
    session: { fromPartition() {} },
  } : load(request, ...rest);
};
const { pluginRoot } = require("../src/pluginpagepath.js");
const { servePage } = require("../src/pluginpages.js");

test("a page is served from the installed package root, not the stale legacy copy", async () => {
  assert.equal(pluginRoot(home, "tapd"), installed);
  const response = await servePage({ url: "reasonix-plugin://tapd/web/index.html" });
  assert.equal(response.status, 200);
  assert.equal(await response.text(), "installed settings page");
});

test("an unregistered plugin still uses its legacy directory", async () => {
  fs.mkdirSync(path.join(home, "plugins", "other", "web"), { recursive: true });
  fs.writeFileSync(path.join(home, "plugins", "other", "web/index.html"), "other legacy page");
  const response = await servePage({ url: "reasonix-plugin://other/web/index.html" });
  assert.equal(response.status, 200);
  assert.equal(await response.text(), "other legacy page");
});

test("a registry root that escapes the home is ignored", () => {
  fs.writeFileSync(path.join(home, "plugin-packages.json"), JSON.stringify({
    plugins: [{ name: "tapd", root: "../../outside" }],
  }));
  assert.equal(pluginRoot(home, "tapd"), legacy);
});
