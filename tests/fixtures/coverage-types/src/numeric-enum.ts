import type { NonNegative } from "@easter-proven-ts/types";

enum Tier {
  Basic = 1,
  Premium = 2,
}

export function tierValue(): NonNegative {
  return Tier.Premium;
}

enum Offset {
  Below = -1,
}

export function offsetValueWrong(): NonNegative {
  return Offset.Below;
}
