// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import "./testkit";
import { ACCOUNT_RETIRED } from "../accountchannel";
import { MockPort } from "../port/mock";
import type { AccountState, AgentPort } from "../port/port";
import { AccountSettings } from "./AccountSettings";
import { SETTINGS } from "./prefsnav";

afterEach(cleanup);

function draw(state: AccountState | null) {
  const port = new MockPort() as unknown as AgentPort;
  render(<AccountSettings port={port} homePort={port} state={state} unread="" reload={() => {}} />);
}

describe("the retired account card", () => {
  it("is hidden in the shipped build", () => {
    expect(ACCOUNT_RETIRED).toBe(true);
  });

  it("draws only version and diagnostics, and offers no sign-in", () => {
    draw({ signedIn: false });
    expect([...document.querySelectorAll(".prefs-card > header h3")].map((h) => h.textContent)).toEqual(["版本与诊断"]);
    expect(document.querySelector('[data-action="account.sign-in"]')).toBeNull();
    expect(document.querySelector('[data-setting="account"]')).toBeNull();
  });

  it("says a signed-in account nothing either, so the card cannot leak through", () => {
    draw({ signedIn: true, user: { handle: "demo", email: "d@example.com", label: "demo" } });
    expect(document.querySelector(".prefs-card > header h3")?.textContent).toBe("版本与诊断");
  });

  it("leaves the account row out of search and out of the page counts", () => {
    const entry = SETTINGS.find((e) => e.anchor === "account");
    expect(entry?.hidden).toBe(true);
  });
});
