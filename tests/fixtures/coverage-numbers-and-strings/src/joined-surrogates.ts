import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function joinedDiffers(): number {
  const text: string = "\uD83D" + "\uDE00";
  const price: PositiveOrZeroNumber = text === "\u{1F600}" ? -1 : 1;
  return price;
}

export function joinedEquals(): number {
  const text: string = "\uD83D" + "\uDE00";
  const price: PositiveOrZeroNumber = text === "\u{1F600}" ? 1 : -1;
  return price;
}

export function joinedParameter(text: string): PositiveOrZeroNumber {
  return text === "\uD83D" + "\uDE00" ? -1 : 1;
}

export function joinedLength(): PositiveOrZeroNumber {
  const text: string = "\uD83D" + "\uDE00";
  return text.length === 2 ? 1 : -1;
}
