// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import "./testkit";
import { App } from "./App";
import { PaneTabs, type TabView } from "./PaneTabs";
import { WorkbenchCount } from "./WorkbenchCount";
import { MockHub } from "../port/mock_hub";
import { setShowsSessionTabs } from "../state/prefs";
import type { RuntimeView } from "../port/hub";

afterEach(cleanup);

const FIRST = "/sessions/pane-1.jsonl";
const SECOND = "/sessions/pane-2.jsonl";

// Two panes over one fixture: the first is a kernel that reports its workbench,
// the second one that never says — the pair a window has to keep apart rather
// than draw alike.
function kernel() {
  const hub = new MockHub(2);
  const build = hub.portFor.bind(hub);
  hub.portFor = (rt: RuntimeView) => {
    const port = build(rt);
    port.providerSetup = async () => null;
    port.welcomeSeen = async () => true;
    return port;
  };
  hub.runtimes = () =>
    Promise.resolve([
      { id: "r1", base: "", root: "~/projects/DeepSeek-Reasonix", name: "DeepSeek-Reasonix", sessionPath: FIRST, surfaces: 3 },
      { id: "r2", base: "/rt/r2", root: "~/projects/DeepSeek-Reasonix", name: "DeepSeek-Reasonix", sessionPath: SECOND },
    ]);
  return hub;
}

const row = (name: RegExp) => screen.findByRole("treeitem", { name });
const words = (n: number) => `工作台有 ${n} 个标签`;
const badgeIn = (el: HTMLElement, n: number) => within(el).queryByRole("img", { name: words(n) });
const paneOf = (id: string) => document.querySelector(`[data-pane="${id}"]`) as HTMLElement;

beforeEach(() => setShowsSessionTabs(true));

describe("a conversation's workbench counts its tabs on its row", () => {
  it("marks the pane that reports tabs and stays silent where the kernel says nothing", async () => {
    render(<App hub={kernel()} />);
    const counted = await row(/并行会话 1/);
    const quiet = await row(/并行会话 2/);
    await waitFor(() => expect(badgeIn(counted, 3)).toBeTruthy());
    expect(quiet.querySelector(".wbcount")).toBeNull();
  });

  it("counts beside the title, before it", async () => {
    render(<App hub={kernel()} />);
    const counted = await row(/并行会话 1/);
    await waitFor(() => expect(badgeIn(counted, 3)).toBeTruthy());
    const badge = badgeIn(counted, 3)!;
    expect(badge.compareDocumentPosition(counted.querySelector(".sesstitle")!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(badge.parentElement).toBe(counted);
  });

  it("says nothing for a conversation no pane has open", async () => {
    render(<App hub={kernel()} />);
    const cold = await row(/站点改版/);
    expect(cold.querySelector(".wbcount")).toBeNull();
  });
});

describe("the tab strip counts the same number the row counts", () => {
  it("draws each pane's own count and none where the kernel is silent", async () => {
    render(<App hub={kernel()} />);
    await screen.findByRole("tab", { name: /并行会话 1/ });
    expect(within(paneOf("r1")).getByRole("img", { name: words(3) }).textContent).toBe("3");
    expect(paneOf("r2").querySelector(".wbcount")).toBeNull();
  });
});

const tab = (id: string, surfaces?: number): TabView => ({
  rt: { id, root: "/w/" + id, name: id, sessionPath: `/sessions/${id}.jsonl`, ...(surfaces ? { surfaces } : {}) } as RuntimeView,
  title: `tab ${id}`,
  run: "idle",
  live: false,
});

function draw(tabs: TabView[], onRename = vi.fn()) {
  render(<PaneTabs tabs={tabs} active={tabs[0].rt.id} showRoot={false} onFocus={() => {}} onClose={() => {}} onRename={onRename} />);
  return { pane: paneOf(tabs[0].rt.id), onRename };
}

describe("a tab's count beside its name", () => {
  it("counts before the name, which is what the title yields to", () => {
    const { pane } = draw([tab("A", 2)]);
    const badge = within(pane).getByRole("img", { name: words(2) });
    expect(badge.compareDocumentPosition(pane.querySelector(".ptab-nm")!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("gives the name the whole room back while it is being renamed", () => {
    draw([tab("A", 2)]);
    fireEvent.doubleClick(paneOf("A"));
    expect(document.querySelector(".ptab-in")).toBeTruthy();
    expect(paneOf("A").querySelector(".wbcount")).toBeNull();
  });

  it("caps what it shows but not what it says", () => {
    const { pane } = draw([tab("A", 14)]);
    expect(within(pane).getByRole("img", { name: words(14) }).textContent).toBe("9+");
  });
});

describe("the count reads a missing number as no answer", () => {
  it.each([
    ["absent", undefined],
    ["zero", 0],
  ])("draws nothing when the kernel reports %s", (_label, n) => {
    const { container } = render(<WorkbenchCount n={n} />);
    expect(container.innerHTML).toBe("");
  });

  it("names one tab as one tab", () => {
    render(<WorkbenchCount n={1} />);
    expect(screen.getByRole("img", { name: words(1) })).toBeTruthy();
  });
});

describe("the count does not disturb what shares its tab", () => {
  it("renames from the tab menu with the count in place", () => {
    const { onRename } = draw([tab("A", 2)]);
    fireEvent.contextMenu(paneOf("A"));
    fireEvent.click(screen.getByRole("menuitem", { name: "重命名" }));
    expect(onRename).toHaveBeenCalledWith(expect.objectContaining({ id: "A" }), "tab A");
  });

  it("closes the pane with the count in place", () => {
    const onClose = vi.fn();
    render(<PaneTabs tabs={[tab("A", 2)]} active="A" showRoot={false} onFocus={() => {}} onClose={onClose} onRename={vi.fn()} />);
    fireEvent.click(within(paneOf("A")).getByRole("button", { name: "关闭这个面板" }));
    expect(onClose).toHaveBeenCalledWith(["A"]);
  });
});

describe("the count does not disturb what shares its row", () => {
  it("keeps an unread row's pip and count as two separate statements", async () => {
    const hub = kernel();
    const tree = await hub.tree();
    hub.tree = () =>
      Promise.resolve(tree.map((ws) => ({ ...ws, sessions: ws.sessions.map((s) => (s.path === FIRST ? { ...s, unread: true } : s)) })));
    render(<App hub={hub} />);
    const counted = await row(/并行会话 1/);
    await waitFor(() => expect(badgeIn(counted, 3)).toBeTruthy());
    expect(within(counted).getByRole("img", { name: "未读" })).toBeTruthy();
    expect(counted.hasAttribute("data-unread")).toBe(true);
  });
});
