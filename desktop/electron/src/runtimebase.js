"use strict";

// A pane's runtime is addressed by its base, /rt/r<n>. A page is opened by a
// pane and its calls go to that pane's runtime; the base reaches this process
// from the renderer, so it is checked here before it can be part of a request
// this process signs with its own credential.
const RUNTIME_BASE = /^\/rt\/r\d+$/;

// runtimeBase answers the base only when it is exactly a runtime base, and ""
// for anything else: "" is the hub's default route, as it was before panes
// named themselves.
function runtimeBase(value) {
  return typeof value === "string" && RUNTIME_BASE.test(value.trim()) ? value.trim() : "";
}

module.exports = { runtimeBase };
