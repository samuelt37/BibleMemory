// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { ReviewPage } from "./ReviewPage";

const session = vi.hoisted(() => {
  const pos = { book: "John", bookId: 43, chapter: 3, verse: null };
  return {
    ranges: [{ id: 1, start: pos, end: pos }],
    loadVersion: 0,
    answers: {},
    results: {},
    setRanges: (_update: unknown) => {}, // NEW: takes an argument
    setAnswers: () => {},
    setResults: () => {},
    newRangeId: () => 2,
  };
});

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => null,
    isLoaded: true,
    isSignedIn: false,
    userId: null,
  }),
  useUser: () => ({ isSignedIn: false }),
  SignedOut: () => null,
  SignInButton: () => null,
}));
vi.mock("@/features/scripture", () => ({
  useBooks: () => ({ data: [], isPending: false, isError: false }),
  RangeCard: () => null,
  // NEW: a fake picker that adds John when clicked
  BookSelect: ({ onChange }: { onChange: (b: unknown) => void }) => (
    <button onClick={() => onChange({ id: 43, book: "John", chapters: 21 })}>
      add john
    </button>
  ),
  bookRangeToDTO: () => ({}),
}));
vi.mock("../context/ReviewSessionContext", () => ({
  useReviewSession: () => session,
}));
vi.mock("../api/useSessions", () => ({
  useSaveSession: () => ({ mutate: () => {} }),
  useSessionHistory: () => ({ data: [] }),
}));
vi.mock("../components/ReviewCard", () => ({ ReviewCard: () => null }));
vi.mock("@/features/notes/components/NoteView", () => ({
  NoteView: () => null,
}));
vi.mock("@/features/notes/api/api", () => ({
  fetchNoteCountsByBook: vi.fn(),
}));
vi.mock("@/features/sources/api/api", () => ({
  fetchPublicSources: async () => [
    { id: 1, name: "jmac", status: "published" },
  ],
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={["/?source=1"]}>
        <ReviewPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );

it("shows a card for a selected source and X removes it", async () => {
  renderPage();
  fireEvent.click(await screen.findByLabelText("Remove jmac"));
  expect(screen.queryByText("jmac")).toBeNull();
});

it("sends sourceIds and shows the wait on a 429", async () => {
  const fetchMock = vi.fn(
    async (_url: string, _init: RequestInit) =>
      new Response(null, { status: 429, headers: { "Retry-After": "12" } }),
  );
  vi.stubGlobal("fetch", fetchMock);
  renderPage();
  fireEvent.click(screen.getByRole("button", { name: "Check" }));
  expect(await screen.findByText("Try again in 12 seconds")).toBeTruthy();
  expect(
    JSON.parse(fetchMock.mock.calls[0][1].body as string).sourceIds,
  ).toEqual([1]);
});

it("adds a book as chapter 1 to chapter 1", () => {
  const setRanges = vi.spyOn(session, "setRanges");
  renderPage();
  fireEvent.click(screen.getByText("add john"));

  const update = setRanges.mock.calls[0][0] as (prev: unknown[]) => unknown[];
  const chapterOne = { book: "John", bookId: 43, chapter: 1, verse: null };
  expect(update([])).toEqual([{ id: 2, start: chapterOne, end: chapterOne }]);
});
