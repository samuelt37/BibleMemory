import { describe, expect, it } from "vitest";
import { findAllRanges, findRanges } from "./useRangeHighlight";

describe("findAllRanges / findRanges", () => {
  it("matches across nested elements, smart punctuation, and collapsed whitespace", () => {
    const root = document.createElement("div");
    root.innerHTML = `<p>In   the <strong>beginning</strong> God \u201ccreated\u201d the\nheavens \u2014 and the earth.</p>`;

    const ranges = findRanges(root, `beginning god "created" the heavens - and`);
    expect(ranges).toHaveLength(1);
    expect(ranges[0].toString().replace(/\s+/g, " ")).toContain("beginning");
  });

  it("finds multiple occurrences and deduplicates identical needles", () => {
    const root = document.createElement("div");
    root.textContent = "Grace upon grace and more grace.";

    const ranges = findAllRanges(root, ["grace", "  GRACE ", ""]);
    expect(ranges).toHaveLength(3);
  });

  it("returns empty array when needles are empty or missing", () => {
    const root = document.createElement("div");
    root.textContent = "Faith, hope, and love.";

    expect(findAllRanges(root, ["   ", ""])).toEqual([]);
    expect(findRanges(root, "not present")).toEqual([]);
  });
});
