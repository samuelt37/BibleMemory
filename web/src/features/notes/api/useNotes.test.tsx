// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { useNotesList } from "./useNotes";
import { fetchNotes } from "./api";

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => null,
    isLoaded: true,
    isSignedIn: false,
    userId: null,
  }),
}));
vi.mock("./api", () => ({ fetchNotes: vi.fn(async () => []) }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function wrapper(url: string) {
  const client = new QueryClient();
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[url]}>{children}</MemoryRouter>
    </QueryClientProvider>
  );
}

describe("useNotesList when signed out", () => {
  it("does not fetch without a source", () => {
    renderHook(() => useNotesList(), { wrapper: wrapper("/notes") });
    expect(fetchNotes).not.toHaveBeenCalled();
  });

  it("sends the selected ids", async () => {
    renderHook(() => useNotesList(), { wrapper: wrapper("/notes?source=1,2") });
    await waitFor(() => expect(fetchNotes).toHaveBeenCalled());
    expect(vi.mocked(fetchNotes).mock.calls[0][0].get("source")).toBe("1,2");
  });

  it("asks the server for sources only when the URL says so", async () => {
    renderHook(() => useNotesList(), {
      wrapper: wrapper("/notes?source=1,2&only=sources"),
    });
    await waitFor(() => expect(fetchNotes).toHaveBeenCalled());
    expect(vi.mocked(fetchNotes).mock.calls[0][0].get("only")).toBe("sources");
  });

  it("does not send only unless it is asked for", async () => {
    renderHook(() => useNotesList(), { wrapper: wrapper("/notes?source=1") });
    await waitFor(() => expect(fetchNotes).toHaveBeenCalled());
    expect(vi.mocked(fetchNotes).mock.calls[0][0].get("only")).toBeNull();
  });
});
