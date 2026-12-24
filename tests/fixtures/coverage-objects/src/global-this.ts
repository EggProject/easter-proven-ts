import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(): PositiveOrZeroNumber {
  return globalThis.Number.isFinite(1) ? 1 : -1;
}
