"use strict";
// Node-only checks for the path layer of a plugin page: what the scheme handler
// will and will not serve. Run with: node desktop/electron/test/pluginpage_unit.js
const assert = require("node:assert");
const path = require("node:path");
const { resolveEntry, pluginOrigin, PAGE_CSP } = require("../src/pluginpagepath");

const root = path.resolve("/tmp/plugins/pm-tapd");
const url = (suffix) => `${pluginOrigin("pm-tapd")}${suffix}`;

assert.equal(resolveEntry(root, "pm-tapd", url("/web/index.html")).path, path.join(root, "web", "index.html"));
assert.equal(resolveEntry(root, "pm-tapd", url("/")).path, path.join(root, "index.html"));
assert.equal(resolveEntry(root, "pm-tapd", url("/web/index.html")).type, "text/html; charset=utf-8");

// A traversal is either refused or normalized back inside the root — the URL
// parser resolves `..` before we see it — and what matters is the invariant:
// nothing outside the plugin's own directory is ever served.
for (const attack of ["/../secrets.json", "/web/../../secrets.json", "/%2e%2e/secrets.json", "/web%5c..%5csecrets.json", "/a%00b"]) {
  const answer = resolveEntry(root, "pm-tapd", url(attack));
  if (answer.status !== 200) {
    assert.ok(answer.status === 403 || answer.status === 400, `${attack} answered ${answer.status}`);
    continue;
  }
  assert.ok(answer.path === root || answer.path.startsWith(root + path.sep), `${attack} escaped to ${answer.path}`);
}

assert.equal(resolveEntry(root, "pm-tapd", "reasonix-plugin://other/index.html").status, 403);
assert.equal(resolveEntry(root, "pm-tapd", "not a url").status, 400);

assert.ok(PAGE_CSP.includes("script-src 'self'"), "remote scripts stay refused");
assert.ok(PAGE_CSP.includes("connect-src https:"), "pages may reach any https origin");
assert.ok(PAGE_CSP.includes("frame-src 'none'"));
assert.ok(PAGE_CSP.includes("http://*.tapd.cn"), "TAPD media may use its http hosts");
assert.ok(!PAGE_CSP.includes("img-src 'self' data: http:"), "generic http images stay refused");
assert.ok(!PAGE_CSP.includes("unsafe-eval"));

console.log("pluginpage_unit: ok");
