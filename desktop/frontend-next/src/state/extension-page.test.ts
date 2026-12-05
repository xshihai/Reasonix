import { describe, expect, it } from "vitest";
import type { ExtensionSurface } from "../port/wire";
import { initialState, reduce } from "./session";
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

  // Closing a page while the model is thinking used to append a surface.expired
  // card to the transcript tail. That card, not the streaming answer, became the
  // last item, so the answer left the live render lane and froze mid-thought. A
  // page never lived in the transcript, so its retirement must not touch items.
  it("retires a closed page without a transcript card, leaving a streaming answer last", () => {
    const opened = foldExtension(initialState, page);
    const thinking = reduce(opened, { kind: "reasoning", text: "pondering" });
    const lastBefore = thinking.items[thinking.items.length - 1];
    if (lastBefore.t !== "say") throw new Error(`expected a streaming say card last, got ${lastBefore.t}`);
    expect(lastBefore.done).toBeFalsy();

    const closed = reduce(thinking, {
      kind: "extension_surface",
      extension: { ...page, code: "surface.expired", view: { slot: "workbench", body: [] } },
    });
    expect(closed.items.filter((i) => i.t === "extension")).toEqual([]);
    expect(closed.items[closed.items.length - 1]).toBe(lastBefore);
    expect(closed.workbench).toEqual([]);
  });
});
