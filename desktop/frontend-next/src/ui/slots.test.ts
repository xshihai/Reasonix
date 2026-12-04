import { describe, expect, it } from "vitest";
import type { ExtensionSurface } from "../port/wire";
import { DEFAULT_SLOT, WORKBENCH_SLOT, isWorkbench, placement } from "./slots";

function surface(pluginId: string, surfaceId: string, slot?: string): ExtensionSurface {
  return { pluginId, surfaceId, kind: "view", view: slot === undefined ? { body: [] } : { slot, body: [] } } as ExtensionSurface;
}

describe("placement vocabulary", () => {
  it("draws an unnamed surface in the rail", () => {
    expect(placement(surface("pm", "summary"))).toBe(DEFAULT_SLOT);
  });

  it("accepts the manifest names for the places we already draw", () => {
    expect(placement(surface("pm", "summary", "rail"))).toBe("sidebar");
    expect(placement(surface("pm", "bar", "composer"))).toBe("composer-trailing");
    expect(placement(surface("pm", "bar", "above_prompt"))).toBe("composer-trailing");
  });

  it("resolves the workbench to a page and nothing else", () => {
    const board = surface("pm", "board", "workbench");
    expect(placement(board)).toBe(WORKBENCH_SLOT);
    expect(isWorkbench(board)).toBe(true);
    expect(isWorkbench(surface("pm", "summary", "rail"))).toBe(false);
  });

  it("lets a name we do not know fall back to the rail instead of nowhere", () => {
    expect(placement(surface("pm", "odd", "sidebar-right"))).toBe(DEFAULT_SLOT);
    expect(placement(surface("pm", "anchor", "anchor"))).toBe(DEFAULT_SLOT);
  });

  it("keeps a user move ahead of what the extension asked for", () => {
    const board = surface("pm", "board", "workbench");
    expect(placement(board, { "pm:board": "sidebar" })).toBe("sidebar");
    expect(isWorkbench(board, { "pm:board": "sidebar" })).toBe(false);
  });
});
