import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import {
  ReviewSessionProvider,
  useReviewSession,
} from "./ReviewSessionContext";

const wrapper = ({ children }: { children: ReactNode }) => (
  <ReviewSessionProvider>{children}</ReviewSessionProvider>
);

describe("ReviewSessionContext", () => {
  it("throws when used outside ReviewSessionProvider", () => {
    expect(() => renderHook(() => useReviewSession())).toThrow(
      "useReviewSession must be used within ReviewSessionProvider",
    );
  });

  it("manages ranges, answers, results, and loadVersion", () => {
    const { result } = renderHook(() => useReviewSession(), { wrapper });

    expect(result.current.ranges).toEqual([]);
    expect(result.current.loadVersion).toBe(0);

    act(() => {
      result.current.addRangeDirectly({
        id: 99,
        start: { book: "Genesis", bookId: 1, chapter: 1, verse: null },
        end: { book: "Genesis", bookId: 1, chapter: 2, verse: null },
      });
    });

    expect(result.current.ranges).toHaveLength(1);
    expect(result.current.ranges[0].id).toBe(1);

    act(() => {
      result.current.setAnswers({ "1": "Creation" });
      result.current.setResults({
        "1": { accuracy: 9, feedback: "Accurate summary." },
      });
    });

    act(() => {
      result.current.loadRanges([
        {
          id: 50,
          start: { book: "John", bookId: 43, chapter: 3, verse: 16 },
          end: { book: "John", bookId: 43, chapter: 3, verse: 18 },
        },
      ]);
    });

    expect(result.current.loadVersion).toBe(1);
    expect(result.current.ranges).toHaveLength(1);
    expect(result.current.ranges[0].id).toBe(1);
    expect(result.current.answers).toEqual({});
    expect(result.current.results).toEqual({});
    expect(result.current.newRangeId()).toBe(2);
  });
});
