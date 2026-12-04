// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { Settings } from "./Settings";
import { MarketGroup } from "./Market";
import { COMMUNITY_RETIRED } from "../communitychannel";
import { MockPort } from "../port/mock";
import { MockHub } from "../port/mock_hub";
import type { AccountState, AgentPort, SessionStatus } from "../port/port";

afterEach(cleanup);

function draw(at: string) {
  const port = new MockPort() as unknown as AgentPort;
  const list = vi.spyOn(port, "marketList");
  render(
    <Settings hub={new MockHub() as never} port={port} status={{ preset: "balanced", toolApprovalMode: "ask" } as SessionStatus}
      theme="light" onTheme={() => {}} contrast="" onContrast={() => {}} weight="" onWeight={() => {}}
      look={{} as never} onLook={() => {}} reloadThemes={() => {}} onClose={() => {}} onChanged={() => {}} onError={() => {}}
      at={at} account={{ signedIn: false } as AccountState} accountUnread="" reloadAccount={() => {}} />,
  );
  return { port, list };
}

it("keeps the community market out of the extensions page", async () => {
  expect(COMMUNITY_RETIRED).toBe(true);
  const { list } = draw("extensions");
  await screen.findByRole("tab", { name: "已安装" });
  expect(screen.queryByRole("tab", { name: "发现" })).toBeNull();
  await userEvent.click(screen.getByRole("button", { name: "添加…" }));
  expect(screen.queryByRole("menuitem", { name: /从市场安装/ })).toBeNull();
  expect(screen.queryByText(/登录后可以在这里发布/)).toBeNull();
  expect(list).not.toHaveBeenCalled();
});

it("lands on the installed tab when asked for the retired market anchor", async () => {
  draw("extensions:market");
  expect((await screen.findByRole("tab", { name: "已安装" })).getAttribute("aria-selected")).toBe("true");
  expect(screen.queryByRole("tab", { name: "发现" })).toBeNull();
});

it("hides the publish prompt even where the market is drawn directly", () => {
  render(<MarketGroup port={new MockPort() as unknown as AgentPort} account={{ signedIn: false } as AccountState}
    onInstalled={() => {}} onSignIn={() => {}} />);
  expect(document.querySelector(".mkt-signin")).toBeNull();
  expect(screen.queryByText(/登录后可以在这里发布/)).toBeNull();
});
