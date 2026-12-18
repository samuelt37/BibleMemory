// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { Sidebar } from "./Sidebar";

const state = vi.hoisted(() => ({
  signedIn: false,
  canPublish: false,
  sources: [
    { id: 1, name: "jmac", status: "published", owned: true, pendingCount: 0 },
    { id: 2, name: "sam", status: "draft", owned: true, pendingCount: 2 },
    {
      id: 3,
      name: "piper",
      status: "published",
      owned: false,
      pendingCount: 0,
    },
  ],
  publish: vi.fn(async () => 2),
  unpublish: vi.fn(async () => {}),
  deleteSource: vi.fn(async () => {}),
}));

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => "tok",
    isLoaded: true,
    isSignedIn: state.signedIn,
    userId: state.signedIn ? "u1" : null,
  }),
  SignedIn: ({ children }: { children: React.ReactNode }) => children,
  SignedOut: () => null,
  SignInButton: () => null,
  UserButton: () => null,
}));
vi.mock("@/features/scripture", () => ({
  useBooks: () => ({ data: [] }),
  dtoToBookRange: () => ({}),
}));
vi.mock("@/features/review", () => ({
  useReviewSession: () => ({ loadRanges: () => {} }),
  useDeleteSession: () => ({ mutate: () => {} }),
  useSessionBookmarks: () => ({ data: [] }),
  useSessionHistory: () => ({ data: [] }),
}));
vi.mock("@/features/sources/api/api", () => ({
  fetchPublicSources: async () => state.sources,
  fetchPermissions: async () => ({ canPublish: state.canPublish }),
  publishSource: state.publish,
  unpublishSource: state.unpublish,
  deleteSource: state.deleteSource, // new
}));
vi.mock("@/components/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuTrigger: ({
    children,
    ...props
  }: React.ComponentProps<"button">) => <button {...props}>{children}</button>,
  DropdownMenuContent: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuItem: ({
    children,
    onClick,
  }: {
    children: React.ReactNode;
    onClick?: () => void;
  }) => <button onClick={onClick}>{children}</button>,
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.restoreAllMocks();
  state.signedIn = false;
  state.canPublish = false;
});

const renderSidebar = (url: string) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[url]}>
        <Sidebar />
      </MemoryRouter>
    </QueryClientProvider>,
  );

const href = (name: string) =>
  screen.getByRole("link", { name }).getAttribute("href");

it("lists sources and toggles one", async () => {
  renderSidebar("/");
  const jmac = await screen.findByRole("button", { name: "jmac" });
  expect(jmac.getAttribute("aria-pressed")).toBe("false");
  fireEvent.click(jmac);
  expect(jmac.getAttribute("aria-pressed")).toBe("true");
});

it("keeps the selected sources in links", async () => {
  renderSidebar("/?source=1");
  await screen.findByRole("button", { name: "jmac" });
  expect(href("BibleReview")).toBe("/?source=1");
  expect(href("Upload notes")).toBe("/notes");
});

it("groups sources under a collapsible Public notes header", async () => {
  renderSidebar("/");
  const header = await screen.findByRole("button", { name: "Public notes" });
  expect(header.getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByRole("button", { name: "jmac" })).toBeTruthy();

  fireEvent.click(header);
  expect(header.getAttribute("aria-expanded")).toBe("false");
  expect(screen.queryByRole("button", { name: "jmac" })).toBeNull();

  fireEvent.click(header);
  expect(screen.getByRole("button", { name: "jmac" })).toBeTruthy();
});

it("browse shows just that source, even when others are selected", async () => {
  renderSidebar("/?source=1");
  await screen.findByRole("button", { name: /^jmac/ });
  expect(href("Browse sam")).toBe("/notes?source=2&only=sources");
  expect(href("Browse jmac")).toBe("/notes?source=1&only=sources");
});

it("clicking a source shows only that source", async () => {
  renderSidebar("/notes?source=1");
  const sam = await screen.findByRole("button", { name: /^sam/ });
  fireEvent.click(sam);
  expect(sam.getAttribute("aria-pressed")).toBe("true");
  expect(
    screen.getByRole("button", { name: /^jmac/ }).getAttribute("aria-pressed"),
  ).toBe("false");
});

it("clicking the selected source again keeps it selected", async () => {
  renderSidebar("/?source=2&only=sources");
  const sam = await screen.findByRole("button", { name: /^sam/ });
  expect(sam.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(sam);
  expect(sam.getAttribute("aria-pressed")).toBe("true");
});

it("the logo keeps the sources-only setting, and upload notes goes back to my notes", async () => {
  renderSidebar("/?source=1&only=sources");
  await screen.findByRole("button", { name: /^jmac/ });
  expect(href("BibleReview")).toBe("/?source=1&only=sources");
  expect(href("Upload notes")).toBe("/notes");
});

it("on the review page a click adds the source, and a second click does nothing", async () => {
  renderSidebar("/?source=1");
  const sam = await screen.findByRole("button", { name: /^sam/ });
  const jmac = screen.getByRole("button", { name: /^jmac/ });
  fireEvent.click(sam);
  expect(sam.getAttribute("aria-pressed")).toBe("true");
  expect(jmac.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(sam);
  expect(sam.getAttribute("aria-pressed")).toBe("true");
  expect(jmac.getAttribute("aria-pressed")).toBe("true");
});

it("on the notes page a click shows only that source", async () => {
  renderSidebar("/notes?source=1");
  const sam = await screen.findByRole("button", { name: /^sam/ });
  fireEvent.click(sam);
  expect(sam.getAttribute("aria-pressed")).toBe("true");
  expect(
    screen.getByRole("button", { name: /^jmac/ }).getAttribute("aria-pressed"),
  ).toBe("false");
});

const rowOf = (name: RegExp) =>
  screen.getByRole("button", { name }).parentElement!;

it("owned sources get an actions menu and others only browse", async () => {
  state.signedIn = true;
  state.canPublish = true;
  renderSidebar("/");
  await screen.findByLabelText("Actions for jmac");
  expect(screen.getByLabelText("Actions for sam")).toBeTruthy();
  expect(screen.queryByLabelText("Actions for piper")).toBeNull();
  expect(screen.getByLabelText("Browse piper")).toBeTruthy();
});

it("publishing is a menu item and asks first", async () => {
  state.signedIn = true;
  state.canPublish = true;
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  renderSidebar("/");
  await screen.findByLabelText("Actions for sam");
  fireEvent.click(
    await within(rowOf(/^sam/)).findByText("Publish 2 new notes"),
  );
  expect(confirm).toHaveBeenCalled();
  await waitFor(() => expect(state.publish).toHaveBeenCalledWith(2, "tok"));
});

it("declining the publish confirmation publishes nothing", async () => {
  state.signedIn = true;
  state.canPublish = true;
  vi.spyOn(window, "confirm").mockReturnValue(false);
  renderSidebar("/");
  await screen.findByLabelText("Actions for sam");
  fireEvent.click(
    await within(rowOf(/^sam/)).findByText("Publish 2 new notes"),
  );
  expect(state.publish).not.toHaveBeenCalled();
});

it("without the permission there is no publish item and no dot", async () => {
  state.signedIn = true;
  state.canPublish = false;
  renderSidebar("/");
  await screen.findByLabelText("Actions for sam");
  const sam = within(rowOf(/^sam/));
  expect(sam.queryByText(/^Publish/)).toBeNull();
  expect(sam.queryByTestId("pending-dot")).toBeNull();
});

it("a dot shows when notes are waiting to be published", async () => {
  state.signedIn = true;
  state.canPublish = true;
  renderSidebar("/");
  await screen.findByLabelText("Actions for sam");
  expect(await within(rowOf(/^sam/)).findByTestId("pending-dot")).toBeTruthy();
  expect(within(rowOf(/^jmac/)).queryByTestId("pending-dot")).toBeNull();
});

it("unpublish is a menu item on published sources, and needs no confirmation", async () => {
  state.signedIn = true;
  state.canPublish = false;
  renderSidebar("/");
  await screen.findByLabelText("Actions for jmac");
  expect(within(rowOf(/^sam/)).queryByText("Unpublish")).toBeNull(); // a draft
  fireEvent.click(within(rowOf(/^jmac/)).getByText("Unpublish"));
  await waitFor(() => expect(state.unpublish).toHaveBeenCalledWith(1, "tok"));
});

it("deleting a source asks first, naming it", async () => {
  state.signedIn = true;
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  renderSidebar("/");
  await screen.findByLabelText("Actions for sam");
  fireEvent.click(within(rowOf(/^sam/)).getByText(/delete source/i));
  expect(confirm).toHaveBeenCalledWith(expect.stringContaining("sam"));
  await waitFor(() =>
    expect(state.deleteSource).toHaveBeenCalledWith(2, "tok"),
  );
});

it("declining the delete confirmation deletes nothing", async () => {
  state.signedIn = true;
  vi.spyOn(window, "confirm").mockReturnValue(false);
  renderSidebar("/");
  await screen.findByLabelText("Actions for sam");
  fireEvent.click(within(rowOf(/^sam/)).getByText(/delete source/i));
  expect(state.deleteSource).not.toHaveBeenCalled();
});

it("a draft source is italic with a tooltip, and nothing says Draft", async () => {
  renderSidebar("/");
  const sam = await screen.findByRole("button", { name: /^sam/ });
  expect(sam.className).toContain("italic");
  expect(sam.getAttribute("title")).toBe("Draft: only you can see it");
  expect(screen.getByRole("button", { name: /^jmac/ }).className).not.toContain(
    "italic",
  );
  expect(screen.queryByText("Draft")).toBeNull();
});
