import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(value: PositiveOrZeroNumber | undefined): PositiveOrZeroNumber {
  return value === undefined ? 0 : value;
}
export function knownWrong(value: PositiveOrZeroNumber | undefined): PositiveOrZeroNumber {
  return value === undefined ? -1 : value;
}
