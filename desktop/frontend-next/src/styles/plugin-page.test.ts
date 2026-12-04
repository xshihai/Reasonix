import { describe, expect, it } from "vitest";

const CSS = import.meta.glob("./studio.css", { query: "?raw", import: "default", eager: true }) as Record<string, string>;

describe("the native plugin page slot", () => {
  const css = Object.values(CSS)[0];

  it("has a measured box so the shell can place the view", () => {
    const rule = css.match(/\.workbench-content > \.plugin-page\s*\{([^}]*)\}/s)?.[1] ?? "";
    expect(rule).toMatch(/flex:\s*1/s);
    expect(rule).toMatch(/height:\s*100%/s);
    expect(rule).toMatch(/min-height:\s*0/s);
  });

  it("reserves space for a visible load error", () => {
    expect(css).toMatch(/\.plugin-page-error\s*\{([^}]*)\}/s);
  });
});
