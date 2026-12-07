"use strict";
const fs = require("node:fs");
const path = require("node:path");

// The scheme a plugin page is served from. It is standard and secure so the
// page has an origin of its own, and supportFetchAPI so a page can fetch its
// own assets; it is never registered as allowed to bypass a security policy.
const PLUGIN_SCHEME = "reasonix-plugin";

// One policy for every plugin page. Pages may reach any https origin — the
// runtime behind them already can, so blocking the page adds no protection
// against its author — but remote code stays refused: a script from elsewhere
// is a new capability, not a data path. inline styles are the price of a page
// written by its author with no build step.
const PAGE_CSP = [
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: https: http://*.tapd.cn http://*.tapd.oa.com http://*.tapd.tencent.com",
  "font-src 'self' https:",
  "media-src https: http://*.tapd.cn http://*.tapd.oa.com http://*.tapd.tencent.com",
  "connect-src https:",
  "frame-src 'none'",
  "form-action 'none'",
  "base-uri 'none'",
  "object-src 'none'",
].join("; ");

const CONTENT_TYPES = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".gif": "image/gif",
  ".webp": "image/webp",
  ".woff": "font/woff",
  ".woff2": "font/woff2",
  ".wasm": "application/wasm",
  ".txt": "text/plain; charset=utf-8",
};

// pluginRoot is where one plugin's files live. The home is explicit so a test
// and a second install (REASONIX_HOME) both work, and never derived from the
// page's own address. An installed package keeps its files under a generation
// root; the name-shaped directory is only the pre-package fallback.
function pluginRoot(home, name) {
  if (!isPluginName(name)) throw new Error(`invalid plugin name ${JSON.stringify(name)}`);
  return installedRoot(home, name) || path.join(home, "plugins", name);
}

function installedRoot(home, name) {
  let state;
  try {
    state = JSON.parse(fs.readFileSync(path.join(home, "plugin-packages.json"), "utf8"));
  } catch {
    return "";
  }
  const entry = state && Array.isArray(state.plugins) ? state.plugins.find((p) => p && p.name === name) : null;
  if (!entry || typeof entry.root !== "string" || !entry.root.trim()) return "";
  const root = path.isAbsolute(entry.root) ? path.resolve(entry.root) : path.resolve(home, entry.root);
  if (!path.isAbsolute(entry.root)) {
    const plugins = path.resolve(home, "plugins");
    if (root !== plugins && !root.startsWith(plugins + path.sep)) return "";
  }
  return root;
}

function isPluginName(name) {
  return typeof name === "string" && /^[a-z0-9][a-z0-9._-]{0,63}$/i.test(name);
}

function pluginOrigin(name) {
  return `${PLUGIN_SCHEME}://${name}`;
}

// resolveEntry turns a request URL into a file inside root, or an error. The
// confinement is on the resolved path, not the string: `web/../../x`, an
// encoded `%2e%2e`, and a Windows backslash all resolve to the same answer.
function resolveEntry(root, name, requestUrl) {
  let url;
  try {
    url = new URL(requestUrl);
  } catch {
    return { status: 400, reason: "malformed url" };
  }
  if (url.hostname !== name) return { status: 403, reason: "unknown plugin" };
  let rel;
  try {
    rel = decodeURIComponent(url.pathname);
  } catch {
    return { status: 400, reason: "malformed path" };
  }
  if (rel === "" || rel === "/") rel = "/index.html";
  if (rel.includes("\\") || rel.includes("\0")) return { status: 403, reason: "refused path" };
  const clean = path.resolve(root);
  const target = path.resolve(clean, "." + rel);
  if (target !== clean && !target.startsWith(clean + path.sep)) {
    return { status: 403, reason: "refused path" };
  }
  return { status: 200, path: target, type: CONTENT_TYPES[path.extname(target).toLowerCase()] || "application/octet-stream" };
}

module.exports = { PLUGIN_SCHEME, PAGE_CSP, CONTENT_TYPES, pluginRoot, pluginOrigin, resolveEntry, isPluginName };
