import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { HighlightedTextarea } from "./HighlightedTextarea";

describe("HighlightedTextarea", () => {
  it("renders textarea and highlights matching text in backdrop", () => {
    const onChange = vi.fn();
    const { container } = render(
      <HighlightedTextarea
        value="God so loved the world"
        onChange={onChange}
        highlight="loved the world"
        markClass="bg-blue-200/70"
      />,
    );

    const textarea = screen.getByPlaceholderText(
      "Summarize the section in your own words...",
    );
    fireEvent.change(textarea, { target: { value: "Updated summary" } });
    expect(onChange).toHaveBeenCalledWith("Updated summary");

    const mark = container.querySelector("mark");
    expect(mark).toBeInTheDocument();
    expect(mark).toHaveTextContent("loved the world");
    expect(mark).toHaveClass("bg-blue-200/70");
  });

  it("does not render mark when highlight does not match", () => {
    const { container } = render(
      <HighlightedTextarea
        value="Faith and hope"
        onChange={vi.fn()}
        highlight="missing"
      />,
    );
    expect(container.querySelector("mark")).not.toBeInTheDocument();
  });
});
