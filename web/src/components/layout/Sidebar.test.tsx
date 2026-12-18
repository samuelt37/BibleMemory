// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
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
  expect(screen.getByText("Draft")).toBeTruthy();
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

it("an owner with permission can publish a source's pending notes", async () => {
  state.signedIn = true;
  state.canPublish = true;
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  renderSidebar("/");

  fireEvent.click(await screen.findByLabelText("Publish 2 new notes in sam"));

  expect(confirm).toHaveBeenCalled();
  await waitFor(() => expect(state.publish).toHaveBeenCalledWith(2, "tok"));
});

it("does not publish when the confirmation is declined", async () => {
  state.signedIn = true;
  state.canPublish = true;
  vi.spyOn(window, "confirm").mockReturnValue(false);
  renderSidebar("/");

  fireEvent.click(await screen.findByLabelText("Publish 2 new notes in sam"));

  expect(state.publish).not.toHaveBeenCalled();
});

it("without the permission the owner can only unpublish", async () => {
  state.signedIn = true;
  state.canPublish = false;
  renderSidebar("/");

  fireEvent.click(await screen.findByLabelText("Unpublish jmac"));
  await waitFor(() => expect(state.unpublish).toHaveBeenCalledWith(1, "tok"));
  expect(screen.queryByLabelText(/^Publish/)).toBeNull();
});

it("shows no controls on someone else's source", async () => {
  state.signedIn = true;
  state.canPublish = true;
  renderSidebar("/");
  await screen.findByRole("button", { name: "piper" });
  expect(screen.queryByLabelText("Unpublish piper")).toBeNull();
  expect(screen.queryByLabelText(/in piper$/)).toBeNull();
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

it("keeps a source's icons on the same row as its name", async () => {
  state.signedIn = true;
  state.canPublish = true;
  renderSidebar("/");

  const publish = await screen.findByLabelText("Publish 2 new notes in sam");
  const samRow = screen.getByRole("button", { name: /^sam/ }).parentElement!;
  expect(samRow.contains(publish)).toBe(true);
  expect(samRow.contains(screen.getByLabelText("Browse sam"))).toBe(true);

  const unpublish = await screen.findByLabelText("Unpublish jmac");
  const jmacRow = screen.getByRole("button", { name: /^jmac/ }).parentElement!;
  expect(jmacRow.contains(unpublish)).toBe(true);
});

it("browse shows just that source, even when others are selected", async () => {
  renderSidebar("/?source=1");
  await screen.findByRole("button", { name: /^jmac/ });
  expect(href("Browse sam")).toBe("/notes?source=2&only=sources");
  expect(href("Browse jmac")).toBe("/notes?source=1&only=sources");
});

it("clicking a source shows only that source", async () => {
  renderSidebar("/?source=1");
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
