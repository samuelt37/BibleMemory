import { describe, expect, it } from "vitest";
import { formatRef, refKey } from "./ref";
import { REF_COLORS, refColor } from "./refColors";

describe("refKey", () => {
  it("formats full and partial verse references consistently", () => {
    expect(refKey({ bookId: 43 })).toBe("43::-::");
    expect(
      refKey({
        bookId: 43,
        chapter: 3,
        verseStart: 16,
        endBookId: 43,
        endChapter: 3,
        verseEnd: 18,
      }),
    ).toBe("43:3:16-43:3:18");
  });
});

describe("formatRef", () => {
  it("formats whole book, whole chapter, single verse, verse range, and cross-chapter range", () => {
    expect(formatRef({ bookId: 43 }, "John")).toBe("John");
    expect(formatRef({ bookId: 43, chapter: 3 }, "John")).toBe("John 3");
    expect(
      formatRef({ bookId: 43, chapter: 3, verseStart: 16 }, "John"),
    ).toBe("John 3:16");
    expect(
      formatRef({ bookId: 43, chapter: 3, verseStart: 16, verseEnd: 16 }, "John"),
    ).toBe("John 3:16");
    expect(
      formatRef({ bookId: 43, chapter: 3, verseStart: 16, verseEnd: 21 }, "John"),
    ).toBe("John 3:16-21");
    expect(
      formatRef(
        {
          bookId: 43,
          chapter: 3,
          verseStart: 16,
          endChapter: 4,
          verseEnd: 2,
        },
        "John",
      ),
    ).toBe("John 3:16–4:2");
  });
});

describe("refColor", () => {
  it("wraps around REF_COLORS", () => {
    expect(refColor(0)).toEqual(REF_COLORS[0]);
    expect(refColor(REF_COLORS.length)).toEqual(REF_COLORS[0]);
    expect(refColor(1)).toEqual(REF_COLORS[1]);
  });
});
