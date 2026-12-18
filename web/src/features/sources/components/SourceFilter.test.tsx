// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { SourceFilter } from "./SourceFilter";

const state = vi.hoisted(() => {
  const defaults = [
    { id: 1, name: "jmac", status: "published", owned: false, pendingCount: 0 },
    { id: 2, name: "sam", status: "draft", owned: true, pendingCount: 1 },
  ];
  return { signedIn: true, defaults, sources: defaults };
});

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({ isSignedIn: state.signedIn }),
}));
// real useSelectedSources (it reads and writes the URL); only the list is faked
vi.mock("../api/useSources", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api/useSources")>()),
  usePublicSources: () => ({ data: state.sources }),
}));
// always-open menu with plain checkboxes, so the tests are about our logic
vi.mock("@/components/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuContent: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuTrigger: ({
    children,
    ...props
  }: React.ComponentProps<"button">) => <button {...props}>{children}</button>,
  DropdownMenuCheckboxItem: ({
    children,
    checked,
    disabled,
    onCheckedChange,
  }: {
    children: React.ReactNode;
    checked?: boolean;
    disabled?: boolean;
    onCheckedChange?: (checked: boolean) => void;
  }) => (
    <label>
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onCheckedChange?.(e.target.checked)}
      />
      {children}
    </label>
  ),
}));

afterEach(() => {
  cleanup();
  state.signedIn = true;
  state.sources = state.defaults;
});

function Probe() {
  return <div data-testid="search">{useLocation().search}</div>;
}

const renderFilter = (url: string) =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <SourceFilter />
      <Probe />
    </MemoryRouter>,
  );

const params = () =>
  new URLSearchParams(screen.getByTestId("search").textContent ?? "");
const box = (name: string | RegExp) =>
  screen.getByLabelText(name) as HTMLInputElement;

it("lists my notes and every source, ticking what is selected", () => {
  renderFilter("/notes?source=1");
  expect(box("My notes").checked).toBe(true);
  expect(box(/^jmac/).checked).toBe(true);
  expect(box(/^sam/).checked).toBe(false);
});

it("ticking and unticking a source updates the URL", () => {
  renderFilter("/notes?source=1");
  fireEvent.click(box(/^sam/));
  expect(params().get("source")).toBe("1,2");
  fireEvent.click(box(/^jmac/));
  expect(params().get("source")).toBe("2");
});

it("unticking my notes shows only the sources, and ticking brings them back", () => {
  renderFilter("/notes?source=1");
  fireEvent.click(box("My notes"));
  expect(params().get("only")).toBe("sources");
  expect(params().get("source")).toBe("1");
  expect(box("My notes").checked).toBe(false);
  fireEvent.click(box("My notes"));
  expect(params().get("only")).toBeNull();
  expect(box("My notes").checked).toBe(true);
});

it("my notes cannot be hidden when no source is selected", () => {
  renderFilter("/notes");
  expect(box("My notes").checked).toBe(true);
  expect(box("My notes").disabled).toBe(true);
});

it("unticking the last source while my notes is hidden brings my notes back", () => {
  renderFilter("/notes?source=1&only=sources");
  expect(box("My notes").checked).toBe(false);
  fireEvent.click(box(/^jmac/));
  expect(params().get("source")).toBeNull();
  expect(params().get("only")).toBeNull();
  expect(box("My notes").checked).toBe(true);
});

it("keeps other filters when the sources change", () => {
  renderFilter("/notes?q=grace&book=43");
  fireEvent.click(box(/^sam/));
  expect(params().get("q")).toBe("grace");
  expect(params().get("book")).toBe("43");
  expect(params().get("source")).toBe("2");
});

it("signed-out visitors can pick sources but have no my notes", () => {
  state.signedIn = false;
  renderFilter("/notes?source=1");
  expect(screen.queryByLabelText("My notes")).toBeNull();
  expect(box(/^jmac/).checked).toBe(true);
});

it("still shows when there are no sources", () => {
  state.sources = [];
  renderFilter("/notes");
  expect(box("My notes").checked).toBe(true);
  expect(screen.getByText(/no public sources yet/i)).toBeTruthy();
});

it("summarises the selection on the button", () => {
  renderFilter("/notes?source=1");
  expect(screen.getByRole("button", { name: /My notes \+ jmac/ })).toBeTruthy();
});
