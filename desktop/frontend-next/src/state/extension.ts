import type { ExtensionSurface } from "../port/wire";
import type { SessionState } from "./session_types";
import { nextId } from "./ids";
import { isWorkbench } from "../ui/slots";

export function foldExtension(s: SessionState, ext: ExtensionSurface): SessionState {
  const same = (p: ExtensionSurface) => p.pluginId === ext.pluginId && p.surfaceId === ext.surfaceId;
  if (ext.code) {
    const at = s.items.findIndex(i => i.t === "extension" && same(i.ext));
    // A workbench page never enters the transcript, so its expiry must not mint
    // one: an expired card at the tail pushes a streaming answer out of the
    // live render lane. A page retires from its bucket alone. A rail view or
    // card that was drawn in the transcript still has to turn into its notice.
    const mint = !(at < 0 && ext.kind === "view" && isWorkbench(ext));
    const items = mint ? s.items.slice() : s.items;
    if (mint) {
      const item = { t: "extension" as const, id: at < 0 ? nextId() : items[at].id, ext };
      if (at < 0) items.push(item);
      else items[at] = item;
    }
    return {
      ...s, items,
      panels: s.panels.filter(p => !same(p)),
      views: s.views.filter(p => !same(p)),
      workbench: s.workbench.filter(p => !same(p)),
      takeovers: Object.fromEntries(Object.entries(s.takeovers).filter(([, p]) => !same(p))),
    };
  }
  if (s.items.some(i => i.t === "extension" && same(i.ext) && i.ext.code)) {
    s = { ...s, items: s.items.filter(i => !(i.t === "extension" && same(i.ext) && i.ext.code)) };
  }
  if (ext.kind === "panel") {
    const at = s.panels.findIndex(same);
    const panels = s.panels.slice();
    if (at < 0) panels.push(ext);
    else panels[at] = ext;
    return { ...s, panels };
  }
  if (ext.kind === "view" && ext.view?.anchor) {
    return { ...s, takeovers: { ...s.takeovers, [ext.view.anchor]: ext } };
  }
  if (ext.kind === "view") {
    // A view that asked for the workbench is a page: it is kept out of the rail
    // and the workbench opens it as a tab. A surface that moves between the two
    // leaves the other list, so a republish cannot leave a copy behind.
    const asPage = isWorkbench(ext);
    const into = asPage ? s.workbench : s.views;
    const other = (asPage ? s.views : s.workbench).filter(p => !same(p));
    const at = into.findIndex(same);
    const next = into.slice();
    if (at < 0) next.push(ext);
    else next[at] = ext;
    return asPage ? { ...s, workbench: next, views: other } : { ...s, views: next, workbench: other };
  }
  const at = s.items.findIndex(i => i.t === "extension" && same(i.ext));
  const items = s.items.slice();
  if (at < 0) items.push({ t: "extension", id: nextId(), ext });
  else items[at] = { t: "extension", id: items[at].id, ext };
  return { ...s, items };
}
