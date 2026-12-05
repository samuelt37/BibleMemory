import { afterEach, describe, expect, it, vi } from "vitest";
import { apiFetch } from "./api";
import { API_URL } from "@/constants/config";

describe("apiFetch", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("sends bearer token and JSON content-type when body is provided", async () => {
    const mockRes = new Response(JSON.stringify({ ok: true }), { status: 200 });
    const fetchSpy = vi.fn().mockResolvedValue(mockRes);
    globalThis.fetch = fetchSpy;

    const res = await apiFetch("/notes", "tok-123", {
      method: "POST",
      body: JSON.stringify({ title: "Test" }),
    });

    expect(res).toBe(mockRes);
    expect(fetchSpy).toHaveBeenCalledWith(`${API_URL}/notes`, {
      method: "POST",
      body: JSON.stringify({ title: "Test" }),
      headers: {
        Authorization: "Bearer tok-123",
        "Content-Type": "application/json",
      },
    });
  });

  it("omits content-type when no body is sent", async () => {
    const fetchSpy = vi.fn().mockResolvedValue(new Response("[]", { status: 200 }));
    globalThis.fetch = fetchSpy;

    await apiFetch("/notes", null);

    expect(fetchSpy).toHaveBeenCalledWith(`${API_URL}/notes`, {
      headers: {
        Authorization: "Bearer null",
      },
    });
  });

  it("throws response text when response is not ok", async () => {
    globalThis.fetch = vi
      .fn()
      .mockResolvedValue(new Response("unauthorized", { status: 401 }));

    await expect(apiFetch("/notes", "bad")).rejects.toThrow("unauthorized");
  });
});
