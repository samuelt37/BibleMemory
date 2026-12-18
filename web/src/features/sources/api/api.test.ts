import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchPermissions, setNoteSources, publishSource, deleteSource } from "./api";

describe("sources api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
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

    it("deleteSource sends a DELETE", async () => {
    const mock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    globalThis.fetch = mock;

    await deleteSource(7, "tok");

    const [url, init] = mock.mock.calls[0];
    expect(String(url)).toContain("/public/sources/7");
    expect(init.method).toBe("DELETE");
  });
});
