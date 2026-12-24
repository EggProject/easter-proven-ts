import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Both = {
  "\uD83D\
\uDE00": PositiveOrZeroNumber;
} & Record<"\u{1F600}", number>;

const key = "\u{1F600}";

export function lowered(both: Both): number {
  both[key] = -1;
  return both["\uD83D\
\uDE00"];
}

export function returnedWithItsCondition(both: Both): PositiveOrZeroNumber {
  both[key] = -1;
  return both["\uD83D\
\uDE00"];
}
