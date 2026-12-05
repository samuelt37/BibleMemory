import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { HighlightToolbar } from "./HighlightToolbar";

const books = [
  { id: 1, book: "Genesis", chapters: 50 },
  { id: 43, book: "John", chapters: 21 },
];

const selection = {
  text: "In the beginning",
  rect: { top: 100, bottom: 120, left: 200, width: 80 } as DOMRect,
  range: {} as Range,
};

describe("HighlightToolbar", () => {
  it("renders color swatches when collapsed and invokes onPick", () => {
    const onPick = vi.fn();
    render(
      <HighlightToolbar
        selection={selection}
        color={null}
        books={books}
        onPick={onPick}
        onSubmit={vi.fn()}
        onCancel={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Highlight yellow" }));
    expect(onPick).toHaveBeenCalledWith("yellow");
  });

  it("supports expanding end range and submitting", () => {
    const onSubmit = vi.fn();
    const onCancel = vi.fn();
    render(
      <HighlightToolbar
        selection={selection}
        color="blue"
        books={books}
        onPick={vi.fn()}
        onSubmit={onSubmit}
        onCancel={onCancel}
      />,
    );

    expect(screen.getByText("Ref")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "+ End" }));
    expect(screen.getByText("From")).toBeInTheDocument();
    expect(screen.getByText("To")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Remove end" }));
    expect(screen.getByText("Ref")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(onSubmit).toHaveBeenCalledWith({
      start: { book: "Genesis", bookId: 1, chapter: 1, verse: null },
      end: { book: "Genesis", bookId: 1, chapter: 1, verse: null },
    });

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});
