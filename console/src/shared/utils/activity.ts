import { idleAfter } from "../constants/refresh";

// What counts as use. Pointer movement counts, so someone reading with the
// mouse on the page isn't idle.
const inputs = ["pointerdown", "pointermove", "keydown", "wheel"] as const;
const throttle = 1_000;

let lastInput = 0;
let idle = false;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

function notify() {
  for (const listener of listeners) listener();
}

// One timer, set for when idle would start, and set again from the last input
// when it fires early, so an input never has to touch the timer.
function check() {
  const quiet = Date.now() - lastInput;
  if (quiet >= idleAfter) {
    timer = undefined;
    idle = true;
    notify();
  } else {
    timer = setTimeout(check, idleAfter - quiet);
  }
}

function onInput() {
  const now = Date.now();
  if (now - lastInput < throttle) return;
  lastInput = now;
  if (idle) {
    idle = false;
    timer = setTimeout(check, idleAfter);
    notify();
  }
}

function start() {
  lastInput = Date.now();
  idle = false;
  for (const input of inputs) {
    window.addEventListener(input, onInput, { capture: true, passive: true });
  }
  timer = setTimeout(check, idleAfter);
}

function stop() {
  for (const input of inputs) {
    window.removeEventListener(input, onInput, { capture: true });
  }
  clearTimeout(timer);
  timer = undefined;
}

/**
 * Whether nobody has used the page for `idleAfter`. Refresh pauses while it's
 * true, so a console left open stops touching the session and the registry's
 * idle rule can end it (design.md, decision 2).
 */
export function isIdle() {
  return idle;
}

/**
 * Calls `listener` when the page goes idle or comes back. Input is watched
 * only while something subscribes, and the first subscriber starts the clock
 * as if someone had just used the page.
 */
export function subscribe(listener: () => void) {
  listeners.add(listener);
  if (listeners.size === 1) start();
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) stop();
  };
}
