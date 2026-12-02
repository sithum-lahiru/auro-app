import { fireEvent } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { idleAfter } from "../constants/refresh";
import { isIdle, subscribe } from "./activity";

const minute = 60_000;
let unsubscribe = () => {};

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  unsubscribe();
  vi.useRealTimers();
});

describe("activity", () => {
  it("goes idle after 15 minutes with no input, and tells its listeners once", () => {
    const listener = vi.fn();
    unsubscribe = subscribe(listener);

    vi.advanceTimersByTime(idleAfter - 1);
    expect(isIdle()).toBe(false);
    vi.advanceTimersByTime(1);
    expect(isIdle()).toBe(true);
    vi.advanceTimersByTime(10 * minute);
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it("counts 15 minutes from the last input", () => {
    unsubscribe = subscribe(() => {});

    vi.advanceTimersByTime(10 * minute);
    fireEvent.pointerMove(document.body);
    vi.advanceTimersByTime(14 * minute);
    expect(isIdle()).toBe(false);
    vi.advanceTimersByTime(minute);
    expect(isIdle()).toBe(true);
  });

  it.each([
    ["a key press", () => fireEvent.keyDown(document.body)],
    ["a click", () => fireEvent.pointerDown(document.body)],
    ["a scroll", () => fireEvent.wheel(document.body)],
  ])("comes back on %s, and goes idle again 15 minutes later", (_, input) => {
    const listener = vi.fn();
    unsubscribe = subscribe(listener);
    vi.advanceTimersByTime(idleAfter);

    input();
    expect(isIdle()).toBe(false);
    expect(listener).toHaveBeenCalledTimes(2);
    vi.advanceTimersByTime(idleAfter);
    expect(isIdle()).toBe(true);
  });

  it("stops watching input once nothing subscribes", () => {
    const listener = vi.fn();
    subscribe(listener)();

    vi.advanceTimersByTime(idleAfter);
    fireEvent.keyDown(document.body);
    expect(listener).not.toHaveBeenCalled();
  });
});
