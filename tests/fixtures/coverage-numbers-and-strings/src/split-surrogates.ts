import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function splitDiffers(): number {
  const text: string = "\uD83D\
\uDE00";
  const price: PositiveOrZeroNumber = text === "\u{1F600}" ? -1 : 1;
  return price;
}

export function splitEquals(): number {
  const text: string = "\uD83D\
\uDE00";
  const price: PositiveOrZeroNumber = text === "\u{1F600}" ? 1 : -1;
  return price;
}
