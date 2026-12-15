// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { Sidebar } from "./Sidebar";

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => null,
    isLoaded: true,
    isSignedIn: false,
    userId: null,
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
  fetchPublicSources: async () => [
    { id: 1, name: "jmac", status: "published" },
    { id: 2, name: "sam", status: "draft" },
  ],
}));

afterEach(cleanup);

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
