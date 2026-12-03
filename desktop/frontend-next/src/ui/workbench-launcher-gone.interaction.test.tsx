// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MockPort } from "../port/mock";
import { WorkbenchPanel } from "./WorkbenchPanel";

afterEach(() => { cleanup(); localStorage.clear(); });

const mount = () =>
  render(<WorkbenchPanel port={new MockPort()} tabs={[]} manual={false} shown scheme="light" changes={[]} onCloseManual={vi.fn()} onSurfaces={vi.fn()} onExternal={vi.fn()} />);

describe("the workbench start menu once the explorer is chosen", () => {
  it("steps aside for the tree it just opened, leaving nothing on the canvas until a file is picked", () => {
    const { container } = mount();
    expect(container.querySelector(".workbench-launcher")).not.toBeNull();
    fireEvent.click(container.querySelector('[data-action="workbench.launch-files"]')!);
    const body = container.querySelector(".workbench-body")!;
    expect(body.hasAttribute("data-files")).toBe(true);
    expect(container.querySelector(".workbench-launcher")).toBeNull();
    expect(container.querySelector(".workbench-state")).toBeNull();
    // The empty canvas column is withdrawn, not blank: the tree holds the row.
    expect(body.hasAttribute("data-blank")).toBe(true);
  });

  it("gives the column back to the file a picked tree row opens", async () => {
    const { container } = mount();
    fireEvent.click(container.querySelector('[data-action="workbench.launch-files"]')!);
    fireEvent.click(await screen.findByRole("button", { name: "README.md" }));
    const body = container.querySelector(".workbench-body")!;
    expect(body.hasAttribute("data-files")).toBe(true);
    expect(body.hasAttribute("data-blank")).toBe(false);
    // Closing that file returns to the blank state.
    fireEvent.click(screen.getByRole("button", { name: "关闭 README.md" }));
    expect(body.hasAttribute("data-blank")).toBe(true);
  });

  it("comes back when the explorer is hidden again", () => {
    const { container } = mount();
    fireEvent.click(container.querySelector('[data-action="workbench.launch-files"]')!);
    fireEvent.click(container.querySelector('[data-action="workbench.files"]')!);
    expect(container.querySelector(".workbench-launcher")).not.toBeNull();
    expect(container.querySelector(".workbench-body")!.hasAttribute("data-blank")).toBe(false);
  });
});
