import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { RefPill } from "./RefPill";

describe("RefPill", () => {
  it("renders non-interactive label when onClick is omitted", () => {
    render(<RefPill label="John 3:16" title="Verse" />);
    expect(screen.getByText("John 3:16")).toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("handles click, hover, focus, and delete callbacks", () => {
    const onClick = vi.fn();
    const onHover = vi.fn();
    const onDelete = vi.fn();

    render(
      <RefPill
        label="John 3:16"
        onClick={onClick}
        onHover={onHover}
        onDelete={onDelete}
      />,
    );

    const pillBtn = screen.getByRole("button", { name: "John 3:16" });
    fireEvent.click(pillBtn);
    expect(onClick).toHaveBeenCalledTimes(1);

    fireEvent.mouseEnter(pillBtn.parentElement!);
    fireEvent.mouseLeave(pillBtn.parentElement!);
    expect(onHover).toHaveBeenNthCalledWith(1, true);
    expect(onHover).toHaveBeenNthCalledWith(2, false);

    fireEvent.click(screen.getByRole("button", { name: "Remove John 3:16" }));
    expect(onDelete).toHaveBeenCalledTimes(1);
  });
});
