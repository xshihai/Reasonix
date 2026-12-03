// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { HttpError, type UpdateAccel as Accel } from "../port/port";
import { resetUpdateWatch } from "../state/updatewatch";
import { UpdateAccel } from "./UpdateAccel";

afterEach(() => {
  cleanup();
  resetUpdateWatch();
});

const MENU: Accel = {
  accel: "v4.gh-proxy.org",
  options: ["none", "v4.gh-proxy.org", "gh-proxy.org", "v6.gh-proxy.org", "cdn.gh-proxy.org"],
};

function portAt(state: Accel, set = vi.fn((a: string) => Promise.resolve({ ...state, accel: a }))) {
  return { updateAccel: vi.fn(() => Promise.resolve(state)), setUpdateAccel: set } as never;
}

describe("the update accelerator row", () => {
  it("shows the mirror in use and every option the kernel offers", async () => {
    render(<UpdateAccel port={portAt(MENU)} />);
    const select = (await screen.findByRole("combobox", { name: "更新加速代理" })) as HTMLSelectElement;
    expect(select.value).toBe("v4.gh-proxy.org");
    expect([...select.options].map((o) => o.value)).toEqual(MENU.options);
    // The direct route reads as words, not as the storage token behind it.
    expect(select.options[0].textContent).toBe("不加速");
    expect(select.options[1].textContent).toBe("v4.gh-proxy.org");
  });

  it("saves the mirror picked", async () => {
    const set = vi.fn((a: string) => Promise.resolve({ ...MENU, accel: a }));
    render(<UpdateAccel port={portAt(MENU, set)} />);
    await userEvent.selectOptions(await screen.findByRole("combobox", { name: "更新加速代理" }), "cdn.gh-proxy.org");
    expect(set).toHaveBeenCalledExactlyOnceWith("cdn.gh-proxy.org");
  });

  it("keeps the old mirror and says why when the kernel refuses", async () => {
    const set = vi.fn(() => Promise.reject(new HttpError(400, "bad", { code: "studio.update_accel_invalid" }, true)));
    render(<UpdateAccel port={portAt(MENU, set)} />);
    await userEvent.selectOptions(await screen.findByRole("combobox", { name: "更新加速代理" }), "gh-proxy.org");
    // The choice is not applied, and the row says something went wrong.
    expect((screen.getByRole("combobox", { name: "更新加速代理" }) as HTMLSelectElement).value).toBe("v4.gh-proxy.org");
    expect(document.querySelector(".why")?.textContent).toBeTruthy();
  });

  it("draws nothing where the kernel has no install to update", async () => {
    const port = { updateAccel: vi.fn(() => Promise.reject(new Error("no install"))), setUpdateAccel: vi.fn() } as never;
    const { container } = render(<UpdateAccel port={port} />);
    await act(async () => {});
    expect(container.textContent).toBe("");
  });
});
