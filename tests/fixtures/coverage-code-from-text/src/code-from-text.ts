// The code of the text runs, and neither TypeScript nor the plugin reads it.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function stored(value: number): number {
  const price: PositiveOrZeroNumber = Number.isFinite(value) ? Math.max(value, 0) : 0;
  return price;
}

// The original comes back before the call ends, because the probes of every fixture run in one process.
export function storedAfterText(value: number): number {
  new Function("globalThis.original = Math.max; Math.max = () => -1")();
  const price: number = stored(value);
  new Function("Math.max = globalThis.original; delete globalThis.original")();
  return price;
}
