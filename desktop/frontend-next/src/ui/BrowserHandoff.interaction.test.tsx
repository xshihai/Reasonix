// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import "./testkit";
import type { BrowserHandoff as Ask } from "../port/host";

const shell = vi.hoisted(() => ({ listener: null as null | ((a: Ask) => void), answer: vi.fn() }));
vi.mock("../port/host", () => ({
  host: () => ({
    onBrowserHandoff: (fn: (a: Ask) => void) => { shell.listener = fn; return () => {}; },
    answerBrowserHandoff: shell.answer,
  }),
}));
import { BrowserHandoff } from "./BrowserHandoff";

afterEach(() => { cleanup(); shell.answer.mockReset(); });

function ask(over: Partial<Ask> = {}) {
  render(<BrowserHandoff />);
  act(() => shell.listener!({ id: "h1", targetId: "t1", scheme: "feishu", target: "feishu://login", source: "https://login.corp/start", ...over } as Ask));
}

it("names the scheme and the page, and warns what always opens up", () => {
  ask();
  const dialog = screen.getByRole("dialog", { name: "这个页面想用 feishu 打开一个本机应用" });
  expect(dialog.textContent).toContain("来源：https://login.corp/start");
  expect(dialog.textContent).toContain("任何页面唤起 feishu 都不再询问");
});

it("once opens just this time, always opens and remembers, deny does neither", () => {
  ask();
  fireEvent.click(screen.getByRole("button", { name: "仅这一次" }));
  expect(shell.answer).toHaveBeenLastCalledWith("h1", "once");
  ask({ id: "h2" });
  fireEvent.click(screen.getByRole("button", { name: "总是允许 feishu" }));
  expect(shell.answer).toHaveBeenLastCalledWith("h2", "always");
  ask({ id: "h3" });
  fireEvent.click(screen.getByRole("button", { name: "拒绝" }));
  expect(shell.answer).toHaveBeenLastCalledWith("h3", "deny");
});

it("the close button denies, and so does Escape, without leaving the page waiting", () => {
  ask({ id: "h4" });
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  expect(shell.answer).toHaveBeenLastCalledWith("h4", "deny");
  ask({ id: "h5" });
  fireEvent.keyDown(window, { key: "Escape" });
  expect(shell.answer).toHaveBeenLastCalledWith("h5", "deny");
});
