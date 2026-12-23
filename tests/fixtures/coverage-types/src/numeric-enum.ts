import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

enum Tier {
  Basic = 1,
  Premium = 2,
}

export function tierValue(): PositiveOrZeroNumber {
  return Tier.Premium;
}

enum Offset {
  Below = -1,
}

export function offsetValueWrong(): PositiveOrZeroNumber {
  return Offset.Below;
}
