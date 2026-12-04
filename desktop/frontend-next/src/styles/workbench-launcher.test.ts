import { describe, expect, it } from "vitest";

const CSS = import.meta.glob("./workbench-launcher.css", { query: "?raw", import: "default", eager: true }) as Record<string, string>;

describe("the workbench launcher", () => {
  const css = Object.values(CSS)[0];
  const rule = css.match(/\.workbench-launcher\s*\{([^}]*)\}/s)?.[1] ?? "";

  it("scrolls inside its own box when the entry list outgrows the canvas", () => {
    expect(rule).toMatch(/max-height:\s*100%/s);
    expect(rule).toMatch(/overflow-y:\s*auto/s);
    expect(rule).toMatch(/scrollbar-gutter:\s*stable/s);
  });
});
