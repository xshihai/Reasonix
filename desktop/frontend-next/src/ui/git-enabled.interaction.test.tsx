// @vitest-environment jsdom
import { act, cleanup, render, renderHook, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import "./testkit";
import { MockPort } from "../port/mock";
import type { AgentPort } from "../port/port";
import type { GitRepoRow } from "../port/workspace";
import { gitEnabled, setGitEnabled } from "../state/gitenabled";
import { WorkbenchExplorerHead } from "./WorkbenchExplorerHead";
import { WorkbenchGit } from "./WorkbenchGit";
import { useGitRepos } from "./useGitRepos";

const row = (dir: string): GitRepoRow => ({ dir, name: dir || "ws", branch: "main", detached: false });
const flush = () => act(async () => { await Promise.resolve(); await Promise.resolve(); });
const changes = [{ path: "a.go", status: "M", unstaged: true }];
const asPort = (port: MockPort) => port as unknown as AgentPort;

beforeEach(() => localStorage.clear());
afterEach(() => {
  cleanup();
  localStorage.clear();
  setGitEnabled(false);
  vi.restoreAllMocks();
});

it("sends nothing and draws nothing while Git is off", async () => {
  const port = new MockPort();
  const read = vi.spyOn(port, "gitRepos");
  const { result } = renderHook(() => useGitRepos(asPort(port), 0, false));
  await flush();
  expect(read).not.toHaveBeenCalled();
  expect(result.current.repos).toEqual([]);
  render(<WorkbenchGit port={asPort(port)} changes={changes} repos={result.current.repos} wrote={0} current="" onOpen={() => {}} onChanged={() => {}} remote={false} />);
  expect(screen.queryByRole("button", { name: /^M\s?a\.go/ })).toBeNull();
});

it("lists the repositories and shows the change once Git is on", async () => {
  const port = new MockPort();
  const read = vi.spyOn(port, "gitRepos").mockResolvedValue({ repos: [row("")], truncated: false });
  const { result } = renderHook(() => useGitRepos(asPort(port), 0, true));
  await flush();
  expect(read).toHaveBeenCalledTimes(1);
  render(<WorkbenchGit port={asPort(port)} changes={changes} repos={result.current.repos} wrote={0} current="" onOpen={() => {}} onChanged={() => {}} remote={false} />);
  expect(screen.getByRole("button", { name: /^M\s?a\.go/ })).toBeTruthy();
});

it("the head's Git button writes the choice the panel reads", async () => {
  const port = new MockPort();
  const head = () => (
    <WorkbenchExplorerHead port={asPort(port)} count={0} revealable={false} hidden={false} onHidden={() => {}}
      git={gitEnabled()} onGit={setGitEnabled} onReveal={() => {}} />
  );
  const { rerender } = render(head());
  const name = "启用 Git 功能";
  expect(screen.getByRole("button", { name }).getAttribute("aria-pressed")).toBe("false");
  await userEvent.click(screen.getByRole("button", { name }));
  expect(localStorage.getItem("rx-git-enabled")).toBe("on");
  rerender(head());
  expect(screen.getByRole("button", { name }).getAttribute("aria-pressed")).toBe("true");
});
