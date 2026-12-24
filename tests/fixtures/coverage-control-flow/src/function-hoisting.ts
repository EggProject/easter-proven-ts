import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function early(): PositiveOrZeroNumber {
  return later();
  function later(): PositiveOrZeroNumber {
    return 1;
  }
}
export function earlyWrong(): PositiveOrZeroNumber {
  return later() - 2;
  function later(): PositiveOrZeroNumber {
    return 1;
  }
}
