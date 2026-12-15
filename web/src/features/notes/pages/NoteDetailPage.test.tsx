// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { NoteDetailPage } from "./NoteDetailPage";

const state = vi.hoisted(() => ({ note: undefined as unknown }));

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => null,
    isLoaded: true,
    isSignedIn: true,
    userId: "u1",
  }),
}));
vi.mock("../api/useNotes", () => ({ useNote: () => ({ data: state.note }) }));
vi.mock("../api/api", () => ({
  createChunk: vi.fn(),
  deleteRef: vi.fn(),
  fetchNoteMedia: async () => null,
}));
vi.mock("@/features/references", () => ({ fetchChunks: async () => [] }));
vi.mock("@/features/references/components/RefBox", () => ({
  RefsBox: ({ onDelete }: { onDelete?: () => void }) =>
    onDelete ? <button>delete ref</button> : <p>refs</p>,
}));
vi.mock("@/features/references/components/RetagButton", () => ({
  RetagButton: () => <button>Retag verses</button>,
}));
vi.mock("../components/NoteView", () => ({ NoteView: () => null }));
vi.mock("../components/NoteMediaViewer", () => ({
  NoteMediaViewer: () => null,
}));
vi.mock("../components/HighlightToolbar", () => ({
  HighlightToolbar: () => <div>highlight toolbar</div>,
}));
vi.mock("../hooks/useTextSelection", () => ({
  useTextSelection: () => ({ selection: { text: "grace" }, clear: () => {} }),
}));
vi.mock("../hooks/useRangeHighlight", () => ({
  useRangeHighlight: () => {},
  scrollToText: () => {},
}));
vi.mock("@/features/scripture/api/useBooks", () => ({
  useBooks: () => ({ data: [] }),
}));

afterEach(() => {
  cleanup();
  state.note = undefined;
});

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={["/notes/5"]}>
      <Routes>
        <Route path="/notes/:id" element={<NoteDetailPage />} />
      </Routes>
    </MemoryRouter>,
  );

function expectEditControls(visible: boolean) {
  for (const text of ["Retag verses", "delete ref", "highlight toolbar"]) {
    const found = screen.queryByText(text);
    if (visible) expect(found).not.toBeNull();
    else expect(found).toBeNull();
  }
}

it("hides edit controls on a read-only note", () => {
  state.note = { id: 5, filename: "jmac.pdf", readOnly: true };
  renderPage();
  expectEditControls(false);
});

it("hides edit controls until the note has loaded", () => {
  renderPage();
  expectEditControls(false);
});

it("shows edit controls on a note you own", () => {
  state.note = { id: 5, filename: "mine.txt", readOnly: false };
  renderPage();
  expectEditControls(true);
});
