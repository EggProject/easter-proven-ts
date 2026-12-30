import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export let limit: PositiveOrZeroNumber = 1;
export function lowered(): void {
  limit = 1;
}
export function read(): PositiveOrZeroNumber {
  return limit;
}
export function readWrong(): PositiveOrZeroNumber {
  return limit - 2;
}
