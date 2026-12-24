import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Named {
  readonly "\u{1F600}": PositiveOrZeroNumber;
}

export function make(): Named {
  return { "\u{1F600}": 1 };
}
