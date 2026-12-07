"use strict";
// The page's half of the broker. A plugin page has no token and no session, so
// the only thing it can do is name a method on its own runtime; the host decides
// whether that plugin is running and the runtime decides whether the method
// exists.
const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("reasonix", {
  // rpc(method, args) resolves with the runtime's result and rejects with the
  // reason the kernel gave, so a page can show what went wrong.
  secrets: {
    status: () => ipcRenderer.invoke("plugin-page:secrets", "status", null),
    save: (values) => ipcRenderer.invoke("plugin-page:secrets", "save", values),
  },
  rpc: (method, args) => ipcRenderer.invoke("plugin-page:rpc", String(method || ""), args ?? null),
  download: (url, filename) => ipcRenderer.invoke("plugin-page:download", url, filename),
  openBrowser: (url) => ipcRenderer.invoke("plugin-page:open-browser", String(url || "")),
});
