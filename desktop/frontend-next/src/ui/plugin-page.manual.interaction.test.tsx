// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import "./testkit";
import { MockPort } from "../port/mock";
import { Pane } from "./Pane";

afterEach(cleanup);

it("offers a declared plugin page as a choice, not as a tab in a new session", async () => {
  const user = userEvent.setup();
  const port = new MockPort();
  vi.spyOn(port, "extensionSurfaces").mockResolvedValue({ surfaces: [] });
  vi.spyOn(port, "extensionPages").mockResolvedValue([{
    pluginId: "tapd", surfaceId: "board", title: "TAPD", entry: "web/index.html",
  }]);
  const open = vi.spyOn(port, "openExtensionPage").mockResolvedValue(undefined);

  render(<Pane port={port} rt={{ id: "r1", base: "/rt/r1", root: "/w", name: "w" }}
    title="w" active visible sideHost={null} side={false} onFocus={() => {}} onReport={() => {}}
    onSessionChanged={() => {}} pulse={0} findPulse={0} onSettings={() => {}} needsProject={false}
    onOpenProject={() => {}} onKeepHere={() => {}} theme="light" dockW={320} dockMax={640} onDockW={() => {}}
    manualBrowser onManualBrowser={() => {}} />);

  const choice = await screen.findByRole("button", { name: "TAPD" });
  expect(screen.queryByRole("tab", { name: "TAPD" })).toBeNull();
  await user.click(choice);
  expect(open).toHaveBeenCalledExactlyOnceWith("tapd", "board");
});
