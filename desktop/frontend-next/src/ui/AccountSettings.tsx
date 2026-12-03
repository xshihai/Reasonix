import { t } from "../i18n";
import type { AccountState, AgentPort } from "../port/port";
import { ACCOUNT_RETIRED } from "../accountchannel";
import { Account } from "./Account";
import { Group } from "./Group";
import { Logs } from "./Logs";
import { SectionCard } from "./SectionCard";
import { TraceExport } from "./TraceExport";
import { Versions } from "./Versions";

interface Props {
  port: AgentPort;
  homePort: AgentPort;
  state: AccountState | null;
  unread: string;
  reload: () => void;
}

export function AccountSettings({ port, homePort, state, unread, reload }: Props) {
  return (
    <>
      {!ACCOUNT_RETIRED && (
        <SectionCard title={t("settings.account")}>
          <Group id="account" title={t("settings.account")} hint={t("settings.account_hint")}>
            <Account port={port} state={state} unread={unread} reload={reload} />
          </Group>
        </SectionCard>
      )}
      <SectionCard title={t("settings.version_and_diagnostics")}>
        <Group id="versions" title={t("common.version")} hint={t("settings.versions_hint")}>
          <Versions port={homePort} />
        </Group>
        <Group id="logs" title={t("about.logs_and_abnormal_exit_records")} hint={t("settings.logs_hint")}>
          <Logs port={homePort} />
        </Group>
        <TraceExport port={port} />
      </SectionCard>
    </>
  );
}
