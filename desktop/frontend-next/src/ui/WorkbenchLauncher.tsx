import { useEffect, useState } from "react";
import { t } from "../i18n";
import type { ExtensionPageEntry } from "../port/surface_replay";
import { isStudioIconName, StudioIcon } from "./StudioIcon";

const ICON_ASSET = /\.(svg|png|jpe?g|gif|webp|avif|ico)$/i;

/** A plugin icon is either a Studio icon name or a file inside the plugin.
 *  The file keeps its manifest path and is served by the plugin's own origin. */
export function pluginIconSource(page: ExtensionPageEntry): string {
  const icon = page.icon?.trim() ?? "";
  if (!icon) return "";
  if (icon.startsWith("data:image/")) return icon;
  if (/^[a-z][a-z0-9+.-]*:/i.test(icon) || icon.includes("\\")) return "";
  if (!icon.includes("/") && !ICON_ASSET.test(icon)) return "";
  if (!/^[a-z0-9][a-z0-9._-]{0,63}$/i.test(page.pluginId)) return "";
  const parts = icon.replace(/^\/+/, "").split("/");
  if (parts.some((part) => part === "" || part === "." || part === "..")) return "";
  return `reasonix-plugin://${page.pluginId}/${parts.map(encodeURIComponent).join("/")}`;
}

export function PluginPageIcon({ page }: { page: ExtensionPageEntry }) {
  const src = pluginIconSource(page);
  const [failed, setFailed] = useState(false);
  useEffect(() => setFailed(false), [src]);
  if (src && !failed) return <img src={src} alt="" onError={() => setFailed(true)} />;
  return <StudioIcon name={isStudioIconName(page.icon) ? page.icon : "plug"} />;
}

export function WorkbenchLauncher({ changes, focus = false, onFiles, onBrowser, onTerminal, recent = [], onOpenFile, pages = [], onOpenPage }: {
  changes: number; focus?: boolean; onFiles: () => void; onBrowser: () => void; onTerminal?: () => void;
  recent?: string[]; onOpenFile?: (path: string) => void;
  pages?: ExtensionPageEntry[]; onOpenPage?: (page: ExtensionPageEntry) => void;
}) {
  return (
    <div className="workbench-launcher" role="group" aria-label={t("common.start")}>
      <p className="workbench-launcher-title">{t("workbench.open_in_the_workbench")}</p>
      <button autoFocus={focus} aria-label={t("workbench.explorer")} data-action="workbench.launch-files" onClick={onFiles}>
        <StudioIcon name="folder" />
        <span><b>{t("workbench.explorer")}{changes > 0 && <small>{changes}</small>}</b><i>{t("workbench.changes_history_and_files")}</i></span>
      </button>
      <button aria-label={t("workbench.browser")} data-action="workbench.launch-browser" onClick={onBrowser}>
        <StudioIcon name="globe" />
        <span><b>{t("workbench.browser")}</b><i>{t("workbench.view_web_pages_beside_the")}</i></span>
      </button>
      {onTerminal && (
        <button aria-label={t("terminal.name")} data-action="workbench.launch-terminal" onClick={onTerminal}>
          <StudioIcon name="terminal" />
          <span><b>{t("terminal.name")}</b><i>{t("terminal.launch_hint")}</i></span>
        </button>
      )}
      {pages.map((page) => (
        <button key={`${page.pluginId}:${page.surfaceId}`} data-action="workbench.launch-plugin-page"
          data-plugin={page.pluginId} data-surface={page.surfaceId} aria-label={page.title || page.surfaceId}
          onClick={() => onOpenPage?.(page)}>
          <PluginPageIcon page={page} />
          <span><b>{page.title || page.surfaceId}</b><i>{t("workbench.plugin_page_hint")}</i></span>
        </button>
      ))}
      {recent.length > 0 && onOpenFile && (
        <div className="workbench-launcher-recent" role="group" aria-label={t("workbench.recently_opened")}>
          <p>{t("workbench.recently_opened")}</p>
          {recent.map((path) => (
            <button key={path} data-action="workbench.launch-recent" data-target={path} title={path} onClick={() => onOpenFile(path)}>
              <StudioIcon name="file" />
              <span>{path.slice(path.lastIndexOf("/") + 1)}</span>
              <i>{path.includes("/") ? path.slice(0, path.lastIndexOf("/") + 1) : ""}</i>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
