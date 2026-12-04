import type { KeyboardEvent } from "react";
import type { HubPort } from "../port/hub";
import { t } from "../i18n";
import { StudioIcon } from "./StudioIcon";

export function WorkspaceOrder({ root, roots, hub, reload, dismiss, onError }: {
  root: string;
  /** The remembered projects in sidebar order, this one among them. */
  roots: string[];
  hub: HubPort;
  reload: () => Promise<void>;
  dismiss: () => void;
  onError: (e: unknown) => void;
}) {
  const at = roots.indexOf(root);
  const last = roots.length - 1;
  const move = async (act: () => Promise<void>) => {
    dismiss();
    try {
      await act();
      await reload();
    } catch (e) {
      onError(e);
    }
  };
  const ends = [
    { key: "top", top: true, icon: "toTop" as const, label: t("common.move_to_top"), disabled: at <= 0,
      act: () => hub.placeWorkspace(root, roots[0]) },
    { key: "bottom", top: false, icon: "toBottom" as const, label: t("common.move_to_bottom"), disabled: at < 0 || at >= last,
      act: () => hub.placeWorkspace(root, "") },
  ];
  return (
    <div className="session-pop-group">
      {([-1, 1] as const).map((direction) => (
        <button key={direction} role="menuitem" data-action="workspace.move" data-target={root} data-value={direction}
          disabled={at < 0 || at + direction < 0 || at + direction > last}
          onClick={() => void move(() => hub.moveWorkspace(root, direction))}>
          <StudioIcon name="arrow" data-flip={direction === 1 ? "" : undefined} />
          <span>{t(direction === -1 ? "common.move_up" : "common.move_down")}</span>
        </button>
      ))}
      {ends.map((end) => (
        <button key={end.key} role="menuitem" data-action="workspace.move" data-target={root} data-value={end.key}
          disabled={end.disabled} onClick={() => void move(end.act)}>
          <StudioIcon name={end.icon} />
          <span>{end.label}</span>
        </button>
      ))}
    </div>
  );
}

export function workspaceMenuKeys(ev: KeyboardEvent<HTMLDivElement>) {
  if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(ev.key)) return;
  ev.preventDefault();
  ev.stopPropagation();
  const items = Array.from(ev.currentTarget.querySelectorAll<HTMLButtonElement>('button[role="menuitem"]:not(:disabled)'));
  if (!items.length) return;
  const at = items.indexOf(document.activeElement as HTMLButtonElement);
  const to = ev.key === "Home" ? 0 : ev.key === "End" ? items.length - 1 : (at + (ev.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
  items[to].focus();
}
