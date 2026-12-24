import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(value: PositiveOrZeroNumber | undefined): PositiveOrZeroNumber {
  return value ? value : 0;
}
export function knownWrong(value: PositiveOrZeroNumber | undefined): PositiveOrZeroNumber {
  return value ? value : -1;
}
