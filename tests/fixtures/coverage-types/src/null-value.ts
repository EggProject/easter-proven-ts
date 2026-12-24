import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(value: PositiveOrZeroNumber | null): PositiveOrZeroNumber {
  return value === null ? 0 : value;
}
export function knownWrong(value: PositiveOrZeroNumber | null): PositiveOrZeroNumber {
  return value === null ? -1 : value;
}
