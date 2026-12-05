import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ReviewCard } from "./ReviewCard";

describe("ReviewCard", () => {
  it("displays score color classes based on accuracy thresholds", () => {
    const { rerender } = render(
      <ReviewCard
        sectionTitle="Genesis 1"
        value="God created the earth."
        onChange={vi.fn()}
        result={{ accuracy: 8, feedback: "Strong summary." }}
      />,
    );
    expect(screen.getByText(/8\/10/)).toHaveClass("text-green-600");

    rerender(
      <ReviewCard
        sectionTitle="Genesis 1"
        value="God created the earth."
        onChange={vi.fn()}
        result={{ accuracy: 5, feedback: "Partial summary." }}
      />,
    );
    expect(screen.getByText(/5\/10/)).toHaveClass("text-yellow-600");

    rerender(
      <ReviewCard
        sectionTitle="Genesis 1"
        value="Wrong."
        onChange={vi.fn()}
        result={{ accuracy: 2, feedback: "Off topic." }}
      />,
    );
    expect(screen.getByText(/2\/10/)).toHaveClass("text-red-600");
  });

  it("highlights quotes on note hover and triggers note callbacks", () => {
    const onOpen = vi.fn();
    const onViewAllNotes = vi.fn();
    const note = {
      noteId: 12,
      title: "Sermon on John 3",
      quote: "your notes on eternal life",
      summaryQuote: "eternal life",
    };

    const { container } = render(
      <ReviewCard
        sectionTitle="John 3:16"
        value="God gives eternal life to believers."
        onChange={vi.fn()}
        result={{
          accuracy: 9,
          feedback: "Great job! This connects with your notes on eternal life.",
          notes: [note],
        }}
        onOpen={onOpen}
        onViewAllNotes={onViewAllNotes}
      />,
    );

    const pill = screen.getByRole("button", { name: "Sermon on John 3" });
    fireEvent.mouseEnter(pill.parentElement!);

    const marks = container.querySelectorAll("mark");
    expect(marks).toHaveLength(2);
    expect(marks[0]).toHaveTextContent("eternal life");
    expect(marks[1]).toHaveTextContent("your notes on eternal life");

    fireEvent.mouseLeave(pill.parentElement!);
    expect(container.querySelectorAll("mark")).toHaveLength(0);

    fireEvent.click(pill);
    expect(onOpen).toHaveBeenCalledWith(note, 0);

    fireEvent.click(screen.getByRole("button", { name: "View all related notes" }));
    expect(onViewAllNotes).toHaveBeenCalledTimes(1);
  });
});
