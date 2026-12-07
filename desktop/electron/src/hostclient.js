"use strict";
const http = require("node:http");
const { runtimeBase } = require("./runtimebase");

// Must match serve.TokenCookie.
const TOKEN_COOKIE = "reasonix_token";
const TIMEOUT_MS = 5000;

// StudioHost reaches the kernel from the process that holds the credential.
// Routing this through the renderer would put the token within reach of the
// page for no reason beyond convenience, and the tray is main's surface anyway.
class StudioHost {
  constructor(origin, token) {
    this.origin = origin;
    this.token = token;
  }

  trayPrefs() {
    return this.json("GET", "/tray/prefs");
  }

  setTrayPrefs(icon, closeToTray) {
    return this.json("PUT", "/tray/prefs", { icon, closeToTray });
  }

  trayState() {
    return this.json("GET", "/tray/state");
  }

  trayRunning() {
    return this.json("GET", "/tray/running");
  }

  // A refusal and an unreachable kernel both answer null here: every caller of
  // this is a surface that has to keep working when the kernel is going down.
  async json(method, path, body) {
    try {
      const res = await this.request(method, path, body);
      return res.status >= 200 && res.status < 300 ? JSON.parse(res.body) : null;
    } catch {
      return null;
    }
  }

  // pluginRPC is a page's broker call, made from the process that holds the
  // token: the page itself never sees one. A refusal carries the kernel's own
  // words back to the page, because "not running" and "no such method" are
  // different things to fix. runtime is the base of the pane that opened the
  // page, so the call reaches that pane's conversation and no other.
  async pluginRPC(plugin, method, args, runtime = "") {
    const name = String(plugin || "");
    let res;
    try {
      res = await this.request("POST", `${runtimeBase(runtime)}/plugins/${encodeURIComponent(name)}/rpc`, { method, args });
    } catch (err) {
      throw new Error(`the kernel is unreachable: ${err.message}`);
    }
    const body = parseJSON(res.body);
    if (res.status < 200 || res.status >= 300) throw refusalError(res.status, res.body, body);
    return body && Object.prototype.hasOwnProperty.call(body, "result") ? body.result : null;
  }

  async pluginSecrets(plugin, operation, values, runtime = "") {
    try {
      if (operation !== "status" && operation !== "save") throw new Error();
      const res = await this.request(operation === "save" ? "POST" : "GET",
        `${runtimeBase(runtime)}/plugins/${encodeURIComponent(plugin)}/secrets`,
        operation === "save" ? { values } : undefined, 120000);
      if (res.status < 200 || res.status >= 300) throw new Error();
      const body = JSON.parse(res.body);
      if (!Array.isArray(body.keys) || !body.keys.every(k => typeof k === "string" && /^[A-Z][A-Z0-9_]{0,63}$/.test(k))) throw new Error();
      return { keys: body.keys, restartRequired: body.restartRequired === true };
    } catch { throw new Error("无法读取或保存插件配置，请检查宿主版本与插件权限"); }
  }

  request(method, path, body, timeout = TIMEOUT_MS) {
    return new Promise((resolve, reject) => {
      const url = new URL(path, this.origin);
      const payload = body === undefined ? null : Buffer.from(JSON.stringify(body));
      const headers = { cookie: `${TOKEN_COOKIE}=${this.token}` };
      if (payload) {
        // The gate refuses a write that does not name this listener, and it is
        // right to: nothing else tells its own page from a page that guessed
        // the port.
        headers.origin = this.origin;
        headers["content-type"] = "application/json";
        headers["content-length"] = payload.length;
      }
      const req = http.request(
        { hostname: url.hostname, port: url.port, path: url.pathname + url.search, method, headers, timeout },
        (res) => {
          let text = "";
          res.setEncoding("utf8");
          res.on("data", (chunk) => (text += chunk));
          res.on("end", () => resolve({ status: res.statusCode, body: text }));
        },
      );
      req.on("timeout", () => req.destroy(new Error("the kernel did not answer")));
      req.on("error", reject);
      if (payload) req.write(payload);
      req.end();
    });
  }
}

// parseJSON answers the parsed body, or null when the body is absent or is not
// JSON. The kernel always sends JSON now, but a proxy or a half-open kernel can
// answer with plain prose, and dropping it is how a page lost the one sentence
// that said what went wrong.
function parseJSON(body) {
  if (!body) return null;
  try {
    return JSON.parse(body);
  } catch {
    return null;
  }
}

// refusalError turns a non-2xx broker answer into the error a page shows. It
// prefers the kernel's structured Reason — the code first, so the page can
// branch, then its redacted message — and falls back to the raw body when the
// answer was not JSON, because an unparsed sentence still beats a bare status.
function refusalError(status, rawBody, body) {
  const detail = body ? body.error || body.message || body.code : "";
  const text = String(rawBody || "").trim();
  return new Error(detail || text || `call refused (${status})`);
}

module.exports = { StudioHost, TOKEN_COOKIE };
