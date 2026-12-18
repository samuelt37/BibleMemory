// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { NoteView } from "./NoteView";

const state = vi.hoisted(() => ({ note: undefined as unknown }));
vi.mock("../api/useNotes", () => ({
  useNote: () => ({ data: state.note, isLoading: false }),
}));

afterEach(cleanup);

it("says which source a note is from", () => {
  state.note = { filename: "sermon.txt", rawText: "text", sourceName: "jmac" };
  render(<NoteView noteId={1} />);
  expect(screen.getByText("jmac")).toBeTruthy();
});

it("labels a note in no source as private", () => {
  state.note = { filename: "mine.txt", rawText: "text", sourceName: null };
  render(<NoteView noteId={1} />);
  expect(screen.getByText("Private")).toBeTruthy();
});
