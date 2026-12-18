import { useEffect, useRef, useState } from "react";
import { useModalFocus } from "./useModalFocus";
import { t } from "../i18n";
import { host, type BrowserHandoff as Ask, type BrowserHandoffDecision as Decision } from "../port/host";
import { listenAction } from "./listen";
import { StudioIcon } from "./StudioIcon";

// A page in the built-in browser leaving the web for a native application — a
// corporate sign-in handing itself to a desktop client over a custom scheme.
// Electron stops the navigation and asks the person: only their answer invokes
// it. once opens it now, always opens it and remembers the scheme for every
// later launch, deny does neither. The kernel and the model are never asked.
export function BrowserHandoff() {
  const [queue, setQueue] = useState<Ask[]>([]);
  const ask = queue[0];

  useEffect(() => host().onBrowserHandoff((next) => setQueue((q) => [...q, next])), []);

  const answer = (decision: Decision) => {
    if (!ask) return;
    host().answerBrowserHandoff(ask.id, decision);
    setQueue((q) => q.slice(1));
  };

  return ask ? <HandoffCard key={ask.id} ask={ask} onAnswer={answer} /> : null;
}

function HandoffCard({ ask, onAnswer }: { ask: Ask; onAnswer: (decision: Decision) => void }) {
  const sheet = useRef<HTMLDivElement>(null);
  useModalFocus(sheet);

  // Escape is a denial, the same answer the button gives: leaving the page
  // waiting on an unanswered ask would hang the navigation it came from.
  useEffect(() => {
    const onKey = (e: Event) => {
      if ((e as KeyboardEvent).key === "Escape") onAnswer("deny");
    };
    return listenAction(window, "keydown", { action: "browser.handoff", value: "deny", listener: onKey });
  }, [onAnswer]);

  return (
    <div ref={sheet} className="askveil" role="dialog" aria-modal="true" aria-labelledby="bhandoff-t">
      <div className="blogin">
        <div className="blogin-head">
          <b id="bhandoff-t">{t("workbench.a_page_wants_to_open", { scheme: ask.scheme })}</b>
          <button type="button" className="blogin-x" data-action="browser.handoff" data-value="deny" aria-label={t("common.close")} title={t("common.close")}
            onClick={() => onAnswer("deny")}>
            <StudioIcon name="close" />
          </button>
        </div>
        <div className="blogin-body">
          {ask.source && <p className="blogin-realm">{t("workbench.the_page_at_source", { source: ask.source })}</p>}
          <p className="blogin-realm">{t("workbench.always_allow_widens", { scheme: ask.scheme })}</p>
        </div>
        <div className="blogin-foot">
          <button type="button" className="blogin-cancel" data-action="browser.handoff" data-value="deny" onClick={() => onAnswer("deny")}>
            {t("common.deny")}
          </button>
          <button type="button" className="blogin-cancel" data-action="browser.handoff" data-value="always" onClick={() => onAnswer("always")}>
            {t("workbench.always_allow_scheme", { scheme: ask.scheme })}
          </button>
          <button type="button" className="blogin-go" data-action="browser.handoff" data-value="once" onClick={() => onAnswer("once")}>
            {t("workbench.open_just_once")}
          </button>
        </div>
      </div>
    </div>
  );
}
