import { act, renderHook, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { apiFetch } from "./api";
import { invalidateRegistry, resetRegistryCache, useRegistry } from "./extend";

vi.mock("./api", () => ({ apiFetch: vi.fn() }));

for (const staleFirst of [true, false]) {
  it(`keeps the fresh registry when the invalidated request completes ${staleFirst ? "first" : "last"}`, async () => {
    resetRegistryCache();
    const fetch = vi.mocked(apiFetch);
    fetch.mockReset();
    const pending: ((value: unknown) => void)[] = [];
    fetch.mockImplementation(() => new Promise((resolve) => pending.push(resolve)));
    const owner = renderHook(() => useRegistry("command"));
    await act(async () => invalidateRegistry());
    expect(fetch).toHaveBeenCalledTimes(2);

    if (staleFirst) {
      await act(async () => pending[0]!({ version: 1, descriptors: [{ id: "stale" }] }));
      expect(owner.result.current.descriptors).toEqual([]);
      const joining = renderHook(() => useRegistry("command"));
      expect(fetch).toHaveBeenCalledTimes(2);
      joining.unmount();
    }
    await act(async () => pending[1]!({ version: 2, descriptors: [{ id: "fresh" }] }));
    if (!staleFirst) {
      await act(async () => pending[0]!({ version: 1, descriptors: [{ id: "stale" }] }));
    }
    expect(owner.result.current.descriptors).toEqual([{ id: "fresh" }]);
    const newcomer = renderHook(() => useRegistry("command"));
    expect(newcomer.result.current.descriptors).toEqual([{ id: "fresh" }]);
    newcomer.unmount();
    owner.unmount();
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3));
  });
}
