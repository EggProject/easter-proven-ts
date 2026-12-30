import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function later(): PositiveOrZeroNumber | (() => PositiveOrZeroNumber) {
  return (): PositiveOrZeroNumber => 1;
}
export function laterWrong(): PositiveOrZeroNumber | (() => PositiveOrZeroNumber) {
  return (): number => -1;
}
