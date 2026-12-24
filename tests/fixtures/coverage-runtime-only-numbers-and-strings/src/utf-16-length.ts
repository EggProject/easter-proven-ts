import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function remaining(): PositiveInteger {
  const text = "\u{1F600}";
  return 2 - text.length;
}
export function compared(): PositiveOrZeroNumber {
  const text: string = "\u{1F600}";
  return text.length === 1 ? 0 : -1;
}
