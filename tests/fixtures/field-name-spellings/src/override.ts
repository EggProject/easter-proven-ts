import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Base {
  readonly "\uD83D\
\uDE02": number;
}

interface Derived extends Base {
  readonly "\uD83D\
\uDE02": PositiveOrZeroNumber;
}

export function negative(): Derived {
  return { "\uD83D\
\uDE02": -1 };
}

export function positive(): Derived {
  return { "\uD83D\
\uDE02": 1 };
}
