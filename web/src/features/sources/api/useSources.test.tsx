// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { useSelectedSources, withSources } from "./useSources";

afterEach(() => {
  cleanup();
});

function wrapper(url: string) {
  return ({ children }: { children: React.ReactNode }) => (
    <MemoryRouter initialEntries={[url]}>{children}</MemoryRouter>
  );
}

const useHarness = () => ({
  ...useSelectedSources(),
  search: useLocation().search,
});

describe("source selection", () => {
  it("ignores bad and duplicate ids", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/?source=1,x,2,1,-3"),
    });
    expect(result.current.sourceIds).toEqual([1, 2]);
  });

  it("toggles a source and keeps other params", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/notes?book=43&source=1"),
    });
    act(() => result.current.toggleSource(2));
    expect(new URLSearchParams(result.current.search).get("source")).toBe(
      "1,2",
    );
    act(() => result.current.toggleSource(1));
    act(() => result.current.toggleSource(2));
    expect(result.current.search).toBe("?book=43");
  });

  it("carries sources into a path", () => {
    expect(withSources("/notes?book=43", [1, 2])).toBe(
      "/notes?book=43&source=1%2C2",
    );
    expect(withSources("/", [])).toBe("/");
  });

  it("marks a path as sources-only", () => {
    expect(withSources("/notes", [1], true)).toBe(
      "/notes?source=1&only=sources",
    );
    expect(withSources("/notes", [], true)).toBe("/notes");
  });

  it("reports whether only the sources are shown", () => {
    const a = renderHook(useHarness, {
      wrapper: wrapper("/notes?source=1&only=sources"),
    });
    expect(a.result.current.onlySources).toBe(true);
    const b = renderHook(useHarness, { wrapper: wrapper("/notes?source=1") });
    expect(b.result.current.onlySources).toBe(false);
    const c = renderHook(useHarness, {
      wrapper: wrapper("/notes?only=sources"),
    });
    expect(c.result.current.onlySources).toBe(false); // nothing selected, so nothing to restrict to
  });

  it("selecting a source replaces the selection and shows only it", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/notes?book=43&source=1,2"),
    });
    act(() => result.current.selectOnly(3));
    const p = new URLSearchParams(result.current.search);
    expect(p.get("source")).toBe("3");
    expect(p.get("only")).toBe("sources");
    expect(p.get("book")).toBe("43");
  });

  it("selecting the only selected source again keeps it", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/notes?source=3&only=sources&q=grace"),
    });
    act(() => result.current.selectOnly(3));
    const p = new URLSearchParams(result.current.search);
    expect(p.get("source")).toBe("3");
    expect(p.get("only")).toBe("sources");
    expect(p.get("q")).toBe("grace");
  });

  it("selecting a source that is selected along with others shows just it", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/notes?source=1,3"),
    });
    act(() => result.current.selectOnly(3));
    expect(new URLSearchParams(result.current.search).get("source")).toBe("3");
  });

  it("adding a source keeps the others, and adding it twice changes nothing", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/?source=1"),
    });
    act(() => result.current.addSource(2));
    expect(new URLSearchParams(result.current.search).get("source")).toBe(
      "1,2",
    );
    act(() => result.current.addSource(2));
    expect(new URLSearchParams(result.current.search).get("source")).toBe(
      "1,2",
    );
  });

  it("adding a source leaves the other settings alone", () => {
    const { result } = renderHook(useHarness, {
      wrapper: wrapper("/?source=1&only=sources&q=grace"),
    });
    act(() => result.current.addSource(2));
    const p = new URLSearchParams(result.current.search);
    expect(p.get("source")).toBe("1,2");
    expect(p.get("only")).toBe("sources");
    expect(p.get("q")).toBe("grace");
  });
});
