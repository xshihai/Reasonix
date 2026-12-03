// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it } from "vitest";
import { gitEnabled, setGitEnabled, useGitEnabled } from "./gitenabled";

beforeEach(() => localStorage.clear());
afterEach(() => {
  localStorage.clear();
  setGitEnabled(false);
});

it("is off until this machine turns it on", () => {
  expect(gitEnabled()).toBe(false);
  setGitEnabled(true);
  expect(gitEnabled()).toBe(true);
  expect(localStorage.getItem("rx-git-enabled")).toBe("on");
  setGitEnabled(false);
  expect(gitEnabled()).toBe(false);
  expect(localStorage.getItem("rx-git-enabled")).toBe("off");
});

it("tells a hook subscriber the moment the choice flips", () => {
  const { result } = renderHook(() => useGitEnabled());
  expect(result.current).toBe(false);
  act(() => setGitEnabled(true));
  expect(result.current).toBe(true);
});

it("follows another tab's write", () => {
  const { result } = renderHook(() => useGitEnabled());
  localStorage.setItem("rx-git-enabled", "on");
  act(() => window.dispatchEvent(new StorageEvent("storage", { key: "rx-git-enabled" })));
  expect(result.current).toBe(true);
});
