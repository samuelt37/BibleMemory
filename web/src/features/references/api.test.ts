import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchChunks } from "@/features/references";

describe("references api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("fetchChunks uses the public route", async () => {
    const mock = vi.fn().mockResolvedValue(new Response("[]", { status: 200 }));
    globalThis.fetch = mock;

    await fetchChunks(5, null);
    expect(String(mock.mock.calls[0][0])).toContain("/public/notes/5/chunks");
  });
});