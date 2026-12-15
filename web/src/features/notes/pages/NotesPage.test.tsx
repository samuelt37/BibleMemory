// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router-dom";
import { NotesPage } from "./NotesPage";

const state = vi.hoisted(() => ({
  signedIn: true,
  notes: [] as unknown[],
  fetchCounts: vi.fn(async () => ({})),
}));

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => null,
    isLoaded: true,
    isSignedIn: state.signedIn,
    userId: state.signedIn ? "u1" : null,
  }),
}));
vi.mock("@/features/scripture", () => ({
  useBooks: () => ({ data: [] }),
  BookSelect: () => null,
}));
vi.mock("../api/useNotes", () => ({
  useNotesList: () => ({ data: state.notes, isLoading: false }),
  useUploadNote: () => ({ mutateAsync: vi.fn() }),
  useUploadTextNote: () => ({ mutate: vi.fn() }),
  useDeleteNote: () => ({ mutate: vi.fn() }),
  fetchNoteDownloadURL: vi.fn(),
}));
vi.mock("../api/api", () => ({ fetchNoteCountsByBook: state.fetchCounts }));
vi.mock("../uploads/uploadStore", () => ({
  useUploads: () => [],
  startUpload: vi.fn(),
  dismissUpload: vi.fn(),
}));

const mine = {
  id: 1,
  filename: "mine.txt",
  sourceType: "text",
  status: "ready",
  sourceName: null,
  readOnly: false,
};
const theirs = {
  id: 2,
  filename: "jmac-notes.pdf",
  sourceType: "file",
  fileSize: 2048,
  status: "ready",
  sourceName: "jmac",
  readOnly: true,
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  state.signedIn = true;
  state.notes = [];
});

function Probe() {
  return <div data-testid="search">{useLocation().search}</div>;
}

const renderPage = (url = "/notes") =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[url]}>
        <NotesPage />
        <Probe />
      </MemoryRouter>
    </QueryClientProvider>,
  );

it("labels each note and hides edit controls on read-only ones", () => {
  state.notes = [mine, theirs];
  renderPage();
  expect(screen.getByText("Private")).toBeTruthy();
  expect(screen.getByText("jmac")).toBeTruthy();
  // only the owned note gets a remove button; only file notes you own get download
  expect(screen.getAllByLabelText("Remove note")).toHaveLength(1);
  expect(screen.queryByLabelText("Download")).toBeNull();
});

it("keeps selected sources when clearing filters", () => {
  state.notes = [mine];
  renderPage("/notes?source=1,2&q=grace&book=43");
  fireEvent.click(screen.getByText("Clear"));
  const params = new URLSearchParams(
    screen.getByTestId("search").textContent ?? "",
  );
  expect(params.get("source")).toBe("1,2");
  expect(params.get("q")).toBeNull();
  expect(params.get("book")).toBeNull();
});

it("hides upload and skips counts when signed out", () => {
  state.signedIn = false;
  renderPage("/notes?source=1");
  expect(screen.queryByText("Upload note")).toBeNull();
  expect(screen.queryByText("Paste text")).toBeNull();
  expect(state.fetchCounts).not.toHaveBeenCalled();
});

it("tells signed-out visitors to pick a source", () => {
  state.signedIn = false;
  renderPage("/notes");
  expect(screen.getByText(/public source in the sidebar/i)).toBeTruthy();
});
