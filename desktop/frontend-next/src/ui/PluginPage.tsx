import { useEffect, useLayoutEffect, useRef } from "react";
import { host } from "../port/host";

/** A plugin page is a native view, not a DOM subtree: this component reserves
 *  the rectangle and asks the shell to place the page in it. The page keeps its
 *  own process and session partition, so React never draws its contents. */
export function PluginPage({ plugin, entry, shown }: { plugin: string; entry: string; shown: boolean }) {
  const slot = useRef<HTMLDivElement>(null);
  const page = useRef("");

  // The page lives as long as this slot does. Opening is allowed to fail: the
  // slot then stays empty rather than showing a stale frame.
  useEffect(() => {
    let live = true;
    page.current = "";
    void host().openPluginPage(plugin, entry).then((id) => {
      if (live) page.current = id;
      else if (id) host().closePluginPage(id);
    });
    return () => {
      live = false;
      if (page.current) host().closePluginPage(page.current);
      page.current = "";
    };
  }, [plugin, entry]);

  useLayoutEffect(() => {
    const el = slot.current;
    const shell = host();
    if (!el || !shown) {
      if (page.current) shell.hidePluginPage(page.current);
      return;
    }
    const place = () => {
      const id = page.current;
      if (!id) return;
      const box = el.getBoundingClientRect();
      if (box.width < 1 || box.height < 1) {
        shell.hidePluginPage(id);
        return;
      }
      shell.showPluginPage(id, { x: box.left, y: box.top, width: box.width, height: box.height });
    };
    // The handle arrives after the first layout pass, so placing is retried when
    // it does rather than assuming it is already there.
    let timer = window.setTimeout(place, 0);
    const again = () => {
      if (timer) clearTimeout(timer);
      timer = window.setTimeout(place, 48);
    };
    // A host older than ResizeObserver still gets the window listener.
    const resize = typeof ResizeObserver === "function" ? new ResizeObserver(again) : null;
    resize?.observe(el);
    addEventListener("resize", again);
    return () => {
      if (timer) clearTimeout(timer);
      resize?.disconnect();
      removeEventListener("resize", again);
      if (page.current) shell.hidePluginPage(page.current);
    };
  }, [shown, plugin, entry]);

  return <div ref={slot} className="plugin-page" data-plugin={plugin} />;
}
