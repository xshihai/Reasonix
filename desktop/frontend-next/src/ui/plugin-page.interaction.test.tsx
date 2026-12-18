// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "./testkit";
import * as hostModule from "../port/host";
import { pushToast } from "../state/toasts";
import { PluginPage } from "./PluginPage";

vi.mock("../state/toasts", () => ({
  pushToast: vi.fn(),
  pushNote: vi.fn(),
  pushOffer: vi.fn(),
  clearToasts: vi.fn(),
}));

const box = () => ({
  x: 10, y: 20, left: 10, top: 20, right: 310, bottom: 220, width: 300, height: 200, toJSON() {},
}) as DOMRect;

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("a plugin page in the workbench", () => {
  it("places the view in the slot and re-places it when the pane's runtime changes", async () => {
    const open = vi.spyOn(hostModule.host(), "openPluginPage")
      .mockResolvedValueOnce("page-1").mockResolvedValueOnce("page-2");
    const show = vi.spyOn(hostModule.host(), "showPluginPage").mockImplementation(() => {});
    const close = vi.spyOn(hostModule.host(), "closePluginPage").mockImplementation(() => {});
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(box);

    const view = render(<PluginPage plugin="tapd" entry="web/index.html" runtime="/rt/r1" shown />);
    await waitFor(() => expect(show).toHaveBeenCalledWith("page-1", { x: 10, y: 20, width: 300, height: 200 }));

    view.rerender(<PluginPage plugin="tapd" entry="web/index.html" runtime="/rt/r2" shown />);
    await waitFor(() => expect(show).toHaveBeenCalledWith("page-2", { x: 10, y: 20, width: 300, height: 200 }));
    expect(close).toHaveBeenCalledWith("page-1");
    expect(open).toHaveBeenCalledTimes(2);
  });

  it("follows a splitter drag before the pointer is released", async () => {
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("page-1");
    const show = vi.spyOn(hostModule.host(), "showPluginPage").mockImplementation(() => {});
    const rect = { ...box() };
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(() => rect as DOMRect);

    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    await waitFor(() => expect(show).toHaveBeenCalledWith("page-1", { x: 10, y: 20, width: 300, height: 200 }));

    rect.width = 420;
    rect.right = 430;
    act(() => window.dispatchEvent(new MouseEvent("pointermove", { buttons: 1, clientX: 200 })));
    await waitFor(() => expect(show).toHaveBeenLastCalledWith("page-1", { x: 10, y: 20, width: 420, height: 200 }));
  });

  it("hides as soon as settings opens, before its veil has painted", async () => {
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("page-1");
    const show = vi.spyOn(hostModule.host(), "showPluginPage").mockImplementation(() => {});
    const hide = vi.spyOn(hostModule.host(), "hidePluginPage").mockImplementation(() => {});
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(box);
    const app = document.createElement("div");
    app.className = "app";
    document.body.appendChild(app);

    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    await waitFor(() => expect(show).toHaveBeenCalled());

    await act(async () => {
      app.setAttribute("data-prefs", "");
      await Promise.resolve();
    });
    expect(hide).toHaveBeenCalledWith("page-1");
    app.remove();
  });

  it("puts the native page away when settings or another layer covers its slot", async () => {
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("page-1");
    const show = vi.spyOn(hostModule.host(), "showPluginPage").mockImplementation(() => {});
    const hide = vi.spyOn(hostModule.host(), "hidePluginPage").mockImplementation(() => {});
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(box);
    let overlay: HTMLDivElement | null = null;
    let covered = false;
    Object.defineProperty(document, "elementsFromPoint", {
      configurable: true,
      value: () => (covered && overlay ? [overlay] : []),
    });

    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    await waitFor(() => expect(show).toHaveBeenCalled());

    overlay = document.createElement("div");
    overlay.style.background = "red";
    document.body.appendChild(overlay);
    covered = true;
    fireEvent(window, new Event("resize"));
    await waitFor(() => expect(hide).toHaveBeenCalledWith("page-1"));
    overlay.remove();
  });

  it("shows why the page is empty when the shell cannot open a view", async () => {
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("");
    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    expect((await screen.findByRole("alert")).textContent).toContain("工作台无法打开插件页面");
  });

  it("shows a load failure instead of leaving a blank frame", async () => {
    let listener: ((state: { id: string; error: string }) => void) | undefined;
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("page-1");
    vi.spyOn(hostModule.host(), "onPluginPageLoadState").mockImplementation((fn) => {
      listener = fn;
      return () => {};
    });
    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    await waitFor(() => expect(listener).toBeTypeOf("function"));
    await act(async () => listener?.({ id: "page-1", error: "文件不存在" }));
    expect((await screen.findByRole("alert")).textContent).toContain("文件不存在");
  });

  it("tells a refused link as a passing notice, never as a page failure", async () => {
    vi.mocked(pushToast).mockClear();
    let notice: ((n: { id: string; code: string; message: string }) => void) | undefined;
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("page-1");
    vi.spyOn(hostModule.host(), "onPluginPageNotice").mockImplementation((fn) => {
      notice = fn;
      return () => {};
    });
    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    await waitFor(() => expect(notice).toBeTypeOf("function"));
    await act(async () => notice?.({ id: "page-1", code: "browser.unavailable", message: "this session has no browser" }));
    // Said from the code, not the kernel's English it arrived with.
    expect(vi.mocked(pushToast)).toHaveBeenCalledWith(expect.stringContaining("内置浏览器"));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("ignores a notice from a page this slot no longer holds", async () => {
    vi.mocked(pushToast).mockClear();
    let notice: ((n: { id: string; code: string; message: string }) => void) | undefined;
    vi.spyOn(hostModule.host(), "openPluginPage").mockResolvedValue("page-1");
    vi.spyOn(hostModule.host(), "onPluginPageNotice").mockImplementation((fn) => {
      notice = fn;
      return () => {};
    });
    render(<PluginPage plugin="tapd" entry="web/index.html" shown />);
    await waitFor(() => expect(notice).toBeTypeOf("function"));
    await act(async () => notice?.({ id: "stale-page", code: "browser.unavailable", message: "gone" }));
    expect(vi.mocked(pushToast)).not.toHaveBeenCalled();
  });
});
