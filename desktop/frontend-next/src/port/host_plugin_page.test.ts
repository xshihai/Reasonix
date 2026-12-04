import { afterEach, expect, it, vi } from "vitest";

async function hostOver(bridge: Record<string, unknown>) {
  vi.resetModules();
  vi.stubGlobal("window", { reasonixHost: { shell: "electron", platform: "darwin", titleBar: false, ...bridge } });
  return (await import("./host")).host();
}

afterEach(() => vi.unstubAllGlobals());

it("opens a plugin page for the pane that shows it, so its calls reach that pane", async () => {
  const openPluginPage = vi.fn().mockResolvedValue("plugin-page-1");
  const host = await hostOver({ openPluginPage });
  expect(await host.openPluginPage("tapd", "index.html", "/rt/r2")).toBe("plugin-page-1");
  expect(openPluginPage).toHaveBeenCalledExactlyOnceWith("tapd", "index.html", "/rt/r2");
});

it("opens a plugin page on the default route when a pane does not name a runtime", async () => {
  const openPluginPage = vi.fn().mockResolvedValue("plugin-page-2");
  const host = await hostOver({ openPluginPage });
  await host.openPluginPage("tapd", "index.html");
  expect(openPluginPage).toHaveBeenCalledExactlyOnceWith("tapd", "index.html", "");
  // A shell older than pane-scoped pages answers no handle, and the tab stays empty.
  expect(await (await hostOver({})).openPluginPage("tapd", "index.html", "/rt/r2")).toBe("");
});
