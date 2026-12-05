import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { RangeCard } from "./RangeCard";
import type { BookInfo } from "../types";

const books: BookInfo[] = [
  { id: 1, book: "Genesis", chapters: 50 },
  { id: 43, book: "John", chapters: 21 },
];

describe("RangeCard", () => {
  it("formats full book, single chapter, and verse ranges accurately", () => {
    const { rerender } = render(
      <RangeCard
        range={{
          id: 1,
          start: { book: "John", bookId: 43, chapter: 1, verse: null },
          end: { book: "John", bookId: 43, chapter: 21, verse: null },
        }}
        books={books}
        onUpdate={vi.fn()}
        onRemove={vi.fn()}
      />,
    );
    expect(screen.getByText("John", { selector: "span" })).toBeInTheDocument();

    rerender(
      <RangeCard
        range={{
          id: 1,
          start: { book: "John", bookId: 43, chapter: 3, verse: null },
          end: { book: "John", bookId: 43, chapter: 3, verse: null },
        }}
        books={books}
        onUpdate={vi.fn()}
        onRemove={vi.fn()}
      />,
    );
    expect(screen.getByText("John 3")).toBeInTheDocument();

    rerender(
      <RangeCard
        range={{
          id: 1,
          start: { book: "Genesis", bookId: 1, chapter: 1, verse: 1 },
          end: { book: "John", bookId: 43, chapter: 3, verse: 16 },
        }}
        books={books}
        onUpdate={vi.fn()}
        onRemove={vi.fn()}
      />,
    );
    expect(screen.getByText("Genesis 1:1 – John 3:16")).toBeInTheDocument();
  });

  it("collapses, expands, and removes range", () => {
    const onRemove = vi.fn();
    render(
      <RangeCard
        range={{
          id: 5,
          start: { book: "John", bookId: 43, chapter: 3, verse: null },
          end: { book: "John", bookId: 43, chapter: 5, verse: null },
        }}
        books={books}
        onUpdate={vi.fn()}
        onRemove={onRemove}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    expect(screen.queryByRole("button", { name: "Done" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByText("John 3–5"));
    expect(screen.getByRole("button", { name: "Done" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Remove range" }));
    expect(onRemove).toHaveBeenCalledWith(5);
  });
});
