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
vi.mock("@/features/notes/api/api", () => ({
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
  expect(href("Upload notes")).toBe("/notes?source=1");
  expect(href("Browse sam")).toBe("/notes?source=1%2C2");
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
