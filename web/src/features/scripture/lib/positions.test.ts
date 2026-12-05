import { describe, expect, it } from "vitest";
import {
  comparePositions,
  isWholeChapterRange,
  parseChapterVerse,
} from "./positions";
import { bookRangeToDTO, dtoToBookRange, type BookInfo } from "../types";

describe("parseChapterVerse", () => {
  it("parses valid chapter and chapter:verse strings", () => {
    expect(parseChapterVerse("3")).toEqual({ chapter: 3, verse: null });
    expect(parseChapterVerse("  12:16  ")).toEqual({ chapter: 12, verse: 16 });
  });

  it("rejects empty, malformed, or chapter < 1 inputs", () => {
    expect(parseChapterVerse("")).toBeNull();
    expect(parseChapterVerse("0")).toBeNull();
    expect(parseChapterVerse("0:1")).toBeNull();
    expect(parseChapterVerse("3:")).toBeNull();
    expect(parseChapterVerse("abc")).toBeNull();
  });
});

describe("comparePositions", () => {
  it("orders by bookId, then chapter, then verse (treating null as 0)", () => {
    const gen1 = { book: "Genesis", bookId: 1, chapter: 1, verse: null };
    const gen1v1 = { book: "Genesis", bookId: 1, chapter: 1, verse: 1 };
    const gen2 = { book: "Genesis", bookId: 1, chapter: 2, verse: 1 };
    const exo1 = { book: "Exodus", bookId: 2, chapter: 1, verse: 1 };

    expect(comparePositions(gen1, gen1v1)).toBeLessThan(0);
    expect(comparePositions(gen1v1, gen2)).toBeLessThan(0);
    expect(comparePositions(gen2, exo1)).toBeLessThan(0);
    expect(comparePositions(gen1v1, gen1v1)).toBe(0);
  });
});

describe("isWholeChapterRange and DTO conversions", () => {
  const books: BookInfo[] = [
    { id: 1, book: "Genesis", chapters: 50 },
    { id: 43, book: "John", chapters: 21 },
  ];

  it("detects whole-chapter single-book ranges", () => {
    expect(
      isWholeChapterRange({
        id: 1,
        start: { book: "John", bookId: 43, chapter: 1, verse: null },
        end: { book: "John", bookId: 43, chapter: 3, verse: null },
      }),
    ).toBe(true);

    expect(
      isWholeChapterRange({
        id: 1,
        start: { book: "John", bookId: 43, chapter: 1, verse: 1 },
        end: { book: "John", bookId: 43, chapter: 3, verse: null },
      }),
    ).toBe(false);

    expect(
      isWholeChapterRange({
        id: 1,
        start: { book: "Genesis", bookId: 1, chapter: 1, verse: null },
        end: { book: "John", bookId: 43, chapter: 1, verse: null },
      }),
    ).toBe(false);
  });

  it("round-trips between BookRange and ScriptureRangeDTO", () => {
    const dto = {
      startBookId: 1,
      startChapter: 1,
      startVerse: 1,
      endBookId: 43,
      endChapter: 3,
      endVerse: 16,
    };

    const range = dtoToBookRange(dto, books, 7);
    expect(range).toEqual({
      id: 7,
      start: { book: "Genesis", bookId: 1, chapter: 1, verse: 1 },
      end: { book: "John", bookId: 43, chapter: 3, verse: 16 },
    });
    expect(bookRangeToDTO(range)).toEqual(dto);
  });

  it("falls back to empty book name when book ID is unknown", () => {
    const range = dtoToBookRange(
      {
        startBookId: 999,
        startChapter: 1,
        startVerse: null,
        endBookId: 999,
        endChapter: 1,
        endVerse: null,
      },
      books,
    );
    expect(range.start.book).toBe("");
    expect(range.end.book).toBe("");
  });
});
