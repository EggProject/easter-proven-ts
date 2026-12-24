import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Named {
  readonly "\uD83D\
\uDE00": PositiveOrZeroNumber;
}

export function readFirst(): number {
  const record = { "\uD83D\
\uDE00": 1, "\u{1F600}": -1 };
  const price: PositiveOrZeroNumber = record["\uD83D\
\uDE00"];
  return price;
}

export function readLast(): number {
  const record = { "\uD83D\
\uDE00": -1, "\u{1F600}": 1 };
  const price: PositiveOrZeroNumber = record["\uD83D\
\uDE00"];
  return price;
}

export function destructured(): number {
  const record = { "\uD83D\
\uDE00": 1, "\u{1F600}": -1 };
  const { "\uD83D\
\uDE00": first } = record;
  const price: PositiveOrZeroNumber = first;
  return price;
}

export function declared(): number {
  const record = { "\uD83D\
\uDE00": 1, "\u{1F600}": -1 };
  const named: Named = record;
  return named["\uD83D\
\uDE00"];
}
