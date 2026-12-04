import { describe, expect, it } from "vitest";
import type { ExtensionSurface } from "../port/wire";
import { initialState } from "./session";
import { foldExtension } from "./extension";

// A page is a view that asked for the workbench and carries an entry. It is
// kept out of the rail, because a page has no primitive tree for the rail to
// draw, and the workbench opens it as a tab instead.
const page: ExtensionSurface = {
  pluginId: "tapd",
  surfaceId: "board",
  kind: "view",
  view: { slot: "workbench", entry: "web/index.html", title: "TAPD 看板", body: [] },
};

describe("a plugin page in the session", () => {
  it("lands in the workbench bucket and not in the rail", () => {
    const s = foldExtension(initialState, page);
    expect(s.workbench.map((p) => p.surfaceId)).toEqual(["board"]);
    expect(s.views).toEqual([]);
    expect(s.workbench[0].view?.entry).toBe("web/index.html");
  });

  it("leaves the workbench when the same surface comes back as a rail view", () => {
    const railed = foldExtension(foldExtension(initialState, page), {
      ...page,
      view: { slot: "sidebar", body: [{ kind: "text", value: "back in the rail" }] },
    });
    expect(railed.workbench).toEqual([]);
    expect(railed.views.map((p) => p.surfaceId)).toEqual(["board"]);
  });
});
