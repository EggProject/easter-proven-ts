import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function prototype(): PositiveOrZeroNumber {
  return Object.getPrototypeOf({}) === Object.prototype ? 1 : -1;
}
