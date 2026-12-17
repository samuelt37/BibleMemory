// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router-dom";
import { NotesPage } from "./NotesPage";

const state = vi.hoisted(() => ({
  signedIn: true,
  canPublish: false,
  notes: [] as unknown[],
  fetchCounts: vi.fn(async () => ({})),
  deleteNote: vi.fn(),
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
  useDeleteNote: () => ({ mutate: state.deleteNote }),
  useCanPublish: () => ({ data: { canPublish: state.canPublish } }),
  fetchNoteDownloadURL: vi.fn(),
}));
vi.mock("../api/api", () => ({ fetchNoteCountsByBook: state.fetchCounts }));
vi.mock("../uploads/uploadStore", () => ({
  useUploads: () => [],
  startUpload: vi.fn(),
  dismissUpload: vi.fn(),
}));
// always-open menu, so the tests are about our items and not about Base UI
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
vi.mock("../components/AddToSourceDialog", () => ({
  AddToSourceDialog: ({ noteId, open }: { noteId: number; open: boolean }) =>
    open ? <div>sources dialog for note {noteId}</div> : null,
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
const ownedFile = {
  id: 3,
  filename: "a.pdf",
  sourceType: "file",
  fileSize: 1024,
  status: "ready",
  sourceName: null,
  readOnly: false,
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  state.signedIn = true;
  state.canPublish = false;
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

it("labels each note and gives only the notes you own an actions menu", () => {
  state.notes = [mine, theirs];
  renderPage();
  expect(screen.getByText("Private")).toBeTruthy();
  expect(screen.getByText("jmac")).toBeTruthy();
  expect(screen.getAllByLabelText("More actions")).toHaveLength(1);
});

it("an owned file note offers add to source, download and delete", () => {
  state.canPublish = true;
  state.notes = [ownedFile];
  renderPage();
  expect(screen.getByText(/add to source/i)).toBeTruthy();
  expect(screen.getByText("Download")).toBeTruthy();
  expect(screen.getByText("Delete")).toBeTruthy();
});

it("a text note has no download", () => {
  state.canPublish = true;
  state.notes = [mine];
  renderPage();
  expect(screen.queryByText("Download")).toBeNull();
  expect(screen.getByText("Delete")).toBeTruthy();
});

it("without the permission there is no add to source", () => {
  state.canPublish = false;
  state.notes = [ownedFile];
  renderPage();
  expect(screen.queryByText(/add to source/i)).toBeNull();
  expect(screen.getByText("Delete")).toBeTruthy();
});

it("add to source opens the dialog for that note", () => {
  state.canPublish = true;
  state.notes = [mine];
  renderPage();
  expect(screen.queryByText(/sources dialog/i)).toBeNull();
  fireEvent.click(screen.getByText(/add to source/i));
  expect(screen.getByText("sources dialog for note 1")).toBeTruthy();
});

it("delete removes the note", () => {
  state.notes = [mine];
  renderPage();
  fireEvent.click(screen.getByText("Delete"));
  expect(state.deleteNote).toHaveBeenCalledWith(1);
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
