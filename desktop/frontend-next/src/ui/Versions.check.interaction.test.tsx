// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import "./testkit";
import { Versions } from "./Versions";
import type { UpdateProgress, VersionHub } from "../port/port";

afterEach(cleanup);

const row = (version: string, current: boolean) => ({ version, tag: `studio-v${version}`, publishedAt: "", hasNotes: false, current, older: false });

const hub = (latest: string): VersionHub => ({
  current: "2.61.0",
  pinned: "",
  stalePin: false,
  latest,
  newer: latest !== "2.61.0",
  versions: latest === "2.61.0" ? [row("2.61.0", true)] : [row(latest, false), row("2.61.0", true)],
});

// The panel reads once on open; a release published while it is open only shows
// up because this button asks again, and it has to ask past the cached answer
// (refresh=1) or it asks GitHub the same question and gets the same reply.
describe("checking for updates by hand", () => {
  it("asks again with refresh and shows the version that appeared", async () => {
    const asked: boolean[] = [];
    const first = hub("2.61.0");
    const then = hub("2.62.0");
    const port = {
      versions: (refresh?: boolean) => {
        asked.push(refresh === true);
        return Promise.resolve(asked.filter((r) => r).length === 0 ? first : then);
      },
      pinVersion: () => Promise.resolve(),
      goToVersion: () => Promise.resolve(),
      cancelVersion: () => Promise.resolve(),
      restartToVersion: () => Promise.resolve(),
      onUpdateProgress: (cb: (p: UpdateProgress) => void) => {
        cb({ version: "", phase: "idle", received: 0, total: 0 });
        return () => {};
      },
    };
    render(<Versions port={port} />);
    const button = await screen.findByRole("button", { name: "检查更新" });
    expect(screen.queryByText("有新版本 2.62.0")).toBeNull();

    button.click();

    await screen.findByText("有新版本 2.62.0");
    expect(asked).toEqual([false, true]);
    await waitFor(() => expect(screen.getByRole("button", { name: "检查更新" })).toBeTruthy());
  });

  it("has nothing to check in a development build", async () => {
    render(<Versions port={{ ...portStub, versions: () => Promise.resolve({ ...hub("2.61.0"), current: "dev" }) }} />);
    await screen.findByText("本地构建");
    expect(screen.queryByRole("button", { name: "检查更新" })).toBeNull();
  });
});

const portStub = {
  versions: () => Promise.resolve(hub("2.61.0")),
  pinVersion: () => Promise.resolve(),
  goToVersion: () => Promise.resolve(),
  cancelVersion: () => Promise.resolve(),
  restartToVersion: () => Promise.resolve(),
  onUpdateProgress: (cb: (p: UpdateProgress) => void) => {
    cb({ version: "", phase: "idle", received: 0, total: 0 });
    return () => {};
  },
};
