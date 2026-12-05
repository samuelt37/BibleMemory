import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { dismissUpload, startUpload, useUploads } from "./uploadStore";

describe("uploadStore", () => {
  it("tracks progress and removes upload when resolved", async () => {
    const { result } = renderHook(() => useUploads());

    let resolveRun!: () => void;
    let reportProgress!: (p: { percent: number; stage: "requesting_url" | "uploading" | "completing" }) => void;

    const file = new File(["hello"], "sermon.mp4", { type: "video/mp4" });
    act(() => {
      startUpload(
        file,
        (onProgress) =>
          new Promise<void>((resolve) => {
            reportProgress = onProgress;
            resolveRun = resolve;
          }),
      );
    });

    expect(result.current).toHaveLength(1);
    expect(result.current[0]).toMatchObject({
      filename: "sermon.mp4",
      percent: 0,
      stage: "requesting_url",
    });

    act(() => {
      reportProgress({ percent: 65, stage: "uploading" });
    });
    expect(result.current[0]).toMatchObject({
      percent: 65,
      stage: "uploading",
    });

    act(() => {
      resolveRun();
    });

    await waitFor(() => {
      expect(result.current).toHaveLength(0);
    });
  });

  it("records error on failure and allows manual dismiss", async () => {
    const consoleSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const { result } = renderHook(() => useUploads());

    const file = new File(["hello"], "broken.mp4", { type: "video/mp4" });
    act(() => {
      startUpload(file, async () => {
        throw new Error("Network timeout");
      });
    });

    await waitFor(() => {
      expect(result.current[0]?.error).toBe("Network timeout");
    });

    const id = result.current[0].id;
    act(() => {
      dismissUpload(id);
    });
    expect(result.current).toHaveLength(0);
    consoleSpy.mockRestore();
  });
});
