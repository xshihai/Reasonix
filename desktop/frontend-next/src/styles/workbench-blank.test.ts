import { expect, it } from "vitest";

const CSS = import.meta.glob("./studio.css", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const css = CSS["./studio.css"]!;

// An open explorer with nothing to show beside it must not reserve the canvas
// column: the tree holds the row, and a separator with nothing to resize is gone too.
it("collapses the canvas column when the explorer has nothing beside it", () => {
  const grid = css.match(/\.workbench-body\[data-blank\]\s*\{([^}]*)\}/)?.[1] ?? "";
  expect(grid).toMatch(/grid-template-columns:\s*minmax\(0,\s*1fr\)\s+0px/);
  const resize = css.match(/\.workbench-body\[data-blank\]\s+\.workbench-tree-resize\s*\{([^}]*)\}/)?.[1] ?? "";
  expect(resize).toMatch(/display:\s*none/);
});
