import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function unwrapped(): PositiveOrZeroNumber {
  return new Number(1).valueOf();
}
export function isKnown(): PositiveOrZeroNumber {
  return Boolean(1).valueOf() && Boolean(1).toString() === "true" ? 1 : -1;
}
