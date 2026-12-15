// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router-dom";
import { useNotesList, useSelectedSources, withSources } from "./useNotes";
import { fetchNotes } from "./api";

vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({ getToken: async () => null, isLoaded: true, isSignedIn: false, userId: null }),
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

const useHarness = () => ({ ...useSelectedSources(), search: useLocation().search });

describe("source selection", () => {
  it("ignores bad and duplicate ids", () => {
    const { result } = renderHook(useHarness, { wrapper: wrapper("/?source=1,x,2,1,-3") });
    expect(result.current.sourceIds).toEqual([1, 2]);
  });

  it("toggles a source and keeps other params", () => {
    const { result } = renderHook(useHarness, { wrapper: wrapper("/notes?book=43&source=1") });
    act(() => result.current.toggleSource(2));
    expect(new URLSearchParams(result.current.search).get("source")).toBe("1,2");
    act(() => result.current.toggleSource(1));
    act(() => result.current.toggleSource(2));
    expect(result.current.search).toBe("?book=43");
  });

  it("carries sources into a path", () => {
    expect(withSources("/notes?book=43", [1, 2])).toBe("/notes?book=43&source=1%2C2");
    expect(withSources("/", [])).toBe("/");
  });
});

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
});