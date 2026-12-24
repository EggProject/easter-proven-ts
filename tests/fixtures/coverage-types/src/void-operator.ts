import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(): PositiveOrZeroNumber {
  return void 0 === undefined ? 1 : -1;
}
export function knownWrong(): PositiveOrZeroNumber {
  return void 0 === undefined ? -1 : 1;
}
