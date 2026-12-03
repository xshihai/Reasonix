import { useEffect, useState } from "react";
import { t } from "../i18n";
import { reason } from "../i18n/kernel";
import type { AgentPort, UpdateAccel as Accel } from "../port/port";
import { refreshUpdateWatch } from "../state/updatewatch";
import { SettingRow } from "./SettingRow";

// Which mirror update traffic travels through. The menu comes from the kernel,
// so the window cannot offer a host the build would refuse. Like the update
// mode, it lives in the user's file and no project can change it.
export function UpdateAccel({ port }: { port: AgentPort }) {
  const [state, setState] = useState<Accel | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    port.updateAccel().then(setState).catch(() => setState(null));
  }, [port]);

  if (!state) return null;

  const choose = async (next: string) => {
    if (next === state.accel || busy) return;
    setBusy(true);
    setError("");
    try {
      setState(await port.setUpdateAccel(next));
      // The catalog was read through the old route; read it again through the
      // one just chosen rather than leaving a stale list on screen.
      void refreshUpdateWatch();
    } catch (e) {
      setError(reason(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <SettingRow id="update-accel" title={t("about.update_accel")} desc={t("about.where_update_traffic_is_fetched")}>
      <select
        aria-label={t("about.update_accel")}
        data-action="update.accel"
        value={state.accel}
        disabled={busy}
        onChange={(e) => void choose(e.target.value)}
      >
        {state.options.map((id) => (
          <option key={id} value={id}>
            {id === "none" ? t("about.accel_none") : id}
          </option>
        ))}
      </select>
      {error && <span className="why">{error}</span>}
    </SettingRow>
  );
}
