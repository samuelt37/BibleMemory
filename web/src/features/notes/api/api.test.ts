import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createChunk,
  deleteRef,
  fetchNoteCountsByBook,
  fetchNoteMedia,
  fetchPermissions,
  setNoteSources,
  publishSource,
} from "./api";

describe("notes api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("createChunk posts chunk payload and parses JSON", async () => {
    const chunk = { id: 1, content: "Note text", refs: [{ bookId: 1 }] };
    globalThis.fetch = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify(chunk), { status: 201 }));

    const got = await createChunk(5, "Note text", [{ bookId: 1 }], "tok");
    expect(got).toEqual(chunk);
  });

  it("deleteRef sends ref fields and returns deleted list", async () => {
    const deleted = [{ chunkId: 1, bookId: 43, chapter: 3 }];
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ deleted }), { status: 200 }),
    );

    const got = await deleteRef(5, { bookId: 43, chapter: 3 }, "tok");
    expect(got).toEqual(deleted);
  });

  it("fetchNoteCountsByBook returns book counts map", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ 1: 3, 43: 7 }), { status: 200 }),
    );

    expect(await fetchNoteCountsByBook("tok")).toEqual({ 1: 3, 43: 7 });
  });

  it("fetchNoteMedia returns null on 204 and JSON otherwise", async () => {
    globalThis.fetch = vi
      .fn()
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ type: "video", url: "https://cdn/v.mp4" }), {
          status: 200,
        }),
      );

    expect(await fetchNoteMedia(1, "tok")).toBeNull();
    expect(await fetchNoteMedia(2, "tok")).toEqual({
      type: "video",
      url: "https://cdn/v.mp4",
    });
  });

  it("fetchNoteMedia uses the public route", async () => {
    const mock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    globalThis.fetch = mock;

    await fetchNoteMedia(5, null);
    expect(String(mock.mock.calls[0][0])).toContain("/public/notes/5/media");
  });

    it("fetchPermissions reads canPublish", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ canPublish: true }), { status: 200 }),
    );
    expect(await fetchPermissions("tok")).toEqual({ canPublish: true });
  });

  it("setNoteSources PUTs the chosen ids", async () => {
    const mock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    globalThis.fetch = mock;

    await setNoteSources(5, [1, 2], "tok");

    const [url, init] = mock.mock.calls[0];
    expect(String(url)).toContain("/notes/5/sources");
    expect(init.method).toBe("PUT");
    expect(JSON.parse(init.body)).toEqual({ sourceIds: [1, 2] });
  });

  it("publishSource posts and returns how many notes went live", async () => {
    const mock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ published: 2 }), { status: 200 }),
    );
    globalThis.fetch = mock;

    expect(await publishSource(7, "tok")).toBe(2);
    const [url, init] = mock.mock.calls[0];
    expect(String(url)).toContain("/public/sources/7/publish");
    expect(init.method).toBe("POST");
  });
});
  