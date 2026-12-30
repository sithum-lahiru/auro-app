import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useRecentFailure } from "./use-recent-failure";

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

it("lasts 3 seconds from the latest failure", () => {
  const { result } = renderHook(() => useRecentFailure());
  expect(result.current.hasFailed).toBe(false);
  act(() => result.current.fail());
  act(() => vi.advanceTimersByTime(2_000));
  act(() => result.current.fail());
  act(() => vi.advanceTimersByTime(2_900));
  expect(result.current.hasFailed).toBe(true);
  act(() => vi.advanceTimersByTime(100));
  expect(result.current.hasFailed).toBe(false);
});
