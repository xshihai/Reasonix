// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import "./testkit";
import { host, type BrowserPageState } from "../port/host";
import type { BrowserTab } from "../port/port";
import { AgentBrowserPanel } from "./BrowserPanel";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

const tabs: BrowserTab[] = [
  { id: "b1", target: "v1", title: "Video", url: "https://video.example/", active: true },
  { id: "b2", target: "v2", title: "Quiet", url: "https://quiet.example/", active: false },
];
const quiet: BrowserPageState = { targetId: "v1", muted: false, audible: false, devTools: false };

let mute: Mock<(target: string, muted: boolean) => Promise<boolean>>;
let tools: Mock<(target: string, open?: boolean) => Promise<boolean>>;
let state: Mock<(target: string) => Promise<BrowserPageState | null>>;
let tell: ((next: BrowserPageState) => void) | undefined;

beforeEach(() => {
  const shell = host();
  vi.spyOn(shell, "drawsBrowserViews").mockReturnValue(true);
  vi.spyOn(shell, "picksBrowserElements").mockReturnValue(false);
  vi.spyOn(shell, "showBrowserView").mockImplementation(() => {});
  vi.spyOn(shell, "hideBrowserView").mockImplementation(() => {});
  mute = vi.fn(async (_target: string, muted: boolean) => muted);
  tools = vi.fn(async (_target: string, open?: boolean) => open ?? true);
  state = vi.fn(async (target: string) => ({ ...quiet, targetId: target }));
  vi.spyOn(shell, "mutesBrowserTabs").mockReturnValue(true);
  vi.spyOn(shell, "opensBrowserDevTools").mockReturnValue(true);
  vi.spyOn(shell, "muteBrowserView").mockImplementation(mute);
  vi.spyOn(shell, "openBrowserDevTools").mockImplementation(tools);
  vi.spyOn(shell, "browserPageState").mockImplementation(state);
  vi.spyOn(shell, "onBrowserPageState").mockImplementation((listener) => {
    tell = listener;
    return () => { tell = undefined; };
  });
});

describe("muting a page and opening its tools", () => {
  it("offers neither where the shell cannot", () => {
    vi.spyOn(host(), "mutesBrowserTabs").mockReturnValue(false);
    vi.spyOn(host(), "opensBrowserDevTools").mockReturnValue(false);
    render(<AgentBrowserPanel tabs={tabs} shown />);
    expect(screen.queryByRole("button", { name: "静音此标签页" })).toBeNull();
    expect(screen.queryByRole("button", { name: "打开开发者工具" })).toBeNull();
  });

  it("mutes the page on screen, and the shell's word marks its tab", async () => {
    render(<AgentBrowserPanel tabs={tabs} shown />);
    const button = screen.getByRole("button", { name: "静音此标签页" });
    expect(button.getAttribute("aria-pressed")).toBe("false");
    expect(screen.getByRole("tab", { name: /Video/ }).querySelector(".btab-mark")).toBeNull();
    fireEvent.click(button);
    await waitFor(() => expect(mute).toHaveBeenCalledWith("v1", true));
    await act(async () => tell?.({ ...quiet, muted: true }));
    const muted = screen.getByRole("button", { name: "取消此标签页的静音" });
    expect(muted.getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByRole("tab", { name: /Video/ }).querySelector(".btab-mark")).toBeTruthy();
    fireEvent.click(muted);
    await waitFor(() => expect(mute).toHaveBeenLastCalledWith("v1", false));
    expect(tools).not.toHaveBeenCalled();
  });

  it("asks what a page already is when it comes on screen, and toggles its tools", async () => {
    state.mockImplementation(async (target: string) => ({ ...quiet, targetId: target, devTools: target === "v2" }));
    render(<AgentBrowserPanel tabs={tabs} shown />);
    fireEvent.click(screen.getByRole("tab", { name: /Quiet/ }));
    expect((await screen.findByRole("button", { name: "关闭开发者工具" })).getAttribute("aria-pressed")).toBe("true");
    expect(state).toHaveBeenCalledWith("v2");
    fireEvent.click(screen.getByRole("button", { name: "关闭开发者工具" }));
    await waitFor(() => expect(tools).toHaveBeenCalledWith("v2"));
    await act(async () => tell?.({ ...quiet, targetId: "v2", devTools: false }));
    expect(screen.getByRole("button", { name: "打开开发者工具" }).getAttribute("aria-pressed")).toBe("false");
    expect(mute).not.toHaveBeenCalled();
  });
});
