import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function continued(): PositiveOrZeroNumber {
  const text: string = "\uD83D\
\uDE00";
  return text === "\u{1F600}" ? -1 : 1;
}

export function continuedName(): PositiveOrZeroNumber {
  const record = { "\uD83D\
\uDE00": 1, "\u{1F600}": -1 };
  return record["\uD83D\
\uDE00"];
}
