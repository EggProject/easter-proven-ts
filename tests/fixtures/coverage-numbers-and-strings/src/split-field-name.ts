import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Named {
  readonly "\uD83D\
\uDE01": PositiveOrZeroNumber;
}

export function readNegative(): number {
  const record = { "\uD83D\
\uDE01": -1 };
  const price: PositiveOrZeroNumber = record["\uD83D\
\uDE01"];
  return price;
}

export function readPositive(): number {
  const record = { "\uD83D\
\uDE01": 1 };
  const price: PositiveOrZeroNumber = record["\uD83D\
\uDE01"];
  return price;
}

export function destructured(): number {
  const { "\uD83D\
\uDE01": price } = { "\uD83D\
\uDE01": -1 };
  const kept: PositiveOrZeroNumber = price;
  return kept;
}

export function declared(): Named {
  return { "\uD83D\
\uDE01": -1 };
}

export function readDeclared(named: Named): PositiveOrZeroNumber {
  return named["\uD83D\
\uDE01"];
}
