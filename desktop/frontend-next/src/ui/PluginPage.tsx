import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { host } from "../port/host";
import { say } from "../i18n/kernel";
import { pushToast } from "../state/toasts";
import { occluded, visibleBox } from "./occlusion";
import { SWAP_MARK } from "./swap";

/** A plugin page is a native view, not a DOM subtree: this component reserves
 *  the rectangle and asks the shell to place the page in it. The page keeps its
 *  own process and session partition, so React never draws its contents.
 *  runtime is the base of the pane showing the page: a page's calls go to that
 *  pane's runtime, so a task it sends lands in the conversation beside it. */
export function PluginPage({ plugin, entry, runtime = "", shown }: { plugin: string; entry: string; runtime?: string; shown: boolean }) {
  const slot = useRef<HTMLDivElement>(null);
  const handle = useRef("");
  const [pageId, setPageId] = useState("");
  const [error, setError] = useState("");

  useEffect(() => host().onPluginPageLoadState((state) => {
    if (state.id === handle.current) setError(state.error);
  }), []);

  // A link that would not open is a passing toast, said from its code so the
  // window speaks its own language rather than the kernel's or the shell's.
  useEffect(() => host().onPluginPageNotice((note) => {
    if (note.id !== handle.current) return;
    const text = say({ code: note.code, error: note.message });
    if (text) pushToast(text);
  }), []);

  // The page lives as long as this slot does. Opening is allowed to fail: the
  // slot then says why rather than showing a stale frame or an empty rectangle.
  useEffect(() => {
    let live = true;
    handle.current = "";
    setPageId("");
    setError("");
    void host().openPluginPage(plugin, entry, runtime).then((id) => {
      if (!live) {
        if (id) host().closePluginPage(id);
        return;
      }
      handle.current = id;
      setPageId(id);
      if (!id) setError("工作台无法打开插件页面");
    }, (e: unknown) => {
      if (live) setError(e instanceof Error ? e.message : String(e));
    });
    return () => {
      live = false;
      if (handle.current) host().closePluginPage(handle.current);
      handle.current = "";
      setPageId("");
    };
  }, [plugin, entry, runtime]);

  useLayoutEffect(() => {
    const el = slot.current;
    const shell = host();
    if (!el || !shown) {
      if (pageId) shell.hidePluginPage(pageId);
      return;
    }
    const place = () => {
      if (!pageId) return;
      const box = visibleBox(el);
      const settings = document.querySelector(".app[data-prefs]") !== null;
      const covered = !!box && typeof document.elementsFromPoint === "function" && occluded(el, box);
      // A native page is above every DOM layer. Settings says it is open
      // before its veil has finished painting, so hide on that signal first;
      // any other overlay is caught by the paint probe.
      if (!box || settings || document.documentElement.hasAttribute(SWAP_MARK) || covered) {
        shell.hidePluginPage(pageId);
        return;
      }
      shell.showPluginPage(pageId, box);
    };
    // The handle arrives after the first layout pass, so placing is retried when
    // it does rather than assuming it is already there.
    let timer = window.setTimeout(place, 0);
    const again = () => {
      if (timer) clearTimeout(timer);
      timer = window.setTimeout(place, 48);
    };
    // A splitter drag changes layout many times between two observer turns.
    // Follow the pointer's frames so the native view resizes with the drag.
    let frame = 0;
    const track = (e: PointerEvent) => {
      if (!(e.buttons & 1) || frame) return;
      frame = requestAnimationFrame(() => {
        frame = 0;
        const box = visibleBox(el);
        if (box) shell.showPluginPage(pageId, box);
      });
    };
    addEventListener("pointermove", track, true);
    // A host older than ResizeObserver still gets the window listener.
    const resize = typeof ResizeObserver === "function" ? new ResizeObserver(again) : null;
    resize?.observe(el);
    const overlays = new MutationObserver(again);
    overlays.observe(document.body, { childList: true, subtree: true, attributes: true });
    overlays.observe(document.documentElement, { attributes: true, attributeFilter: [SWAP_MARK, "style", "class"] });
    // Settings is a full-screen layer with a known switch; act on that switch
    // in the mutation turn itself so opening it never waits for a timer.
    const app = document.querySelector(".app");
    const prefsWatch = app ? new MutationObserver(() => place()) : null;
    if (app && prefsWatch) prefsWatch.observe(app, { attributes: true, attributeFilter: ["data-prefs"] });
    document.addEventListener("transitionend", again, true);
    document.addEventListener("animationend", again, true);
    addEventListener("resize", again);
    const poll = window.setInterval(again, 400);
    return () => {
      if (timer) clearTimeout(timer);
      if (frame) cancelAnimationFrame(frame);
      clearInterval(poll);
      resize?.disconnect();
      overlays.disconnect();
      prefsWatch?.disconnect();
      document.removeEventListener("transitionend", again, true);
      document.removeEventListener("animationend", again, true);
      removeEventListener("pointermove", track, true);
      removeEventListener("resize", again);
      if (pageId) shell.hidePluginPage(pageId);
    };
  }, [shown, pageId]);

  return <div ref={slot} className="plugin-page" data-plugin={plugin}>
    {error && <div className="plugin-page-error" role="alert">{error}</div>}
  </div>;
}
