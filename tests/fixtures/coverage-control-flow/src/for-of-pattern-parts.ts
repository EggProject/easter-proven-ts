import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function patternDefault(lines: readonly { price?: PositiveOrZeroNumber }[]): PositiveOrZeroNumber {
  let largest = 0;
  for (const { price = 1 } of lines) { largest = Math.max(largest, price); }
  return largest;
}
export function patternDefaultWrong(lines: readonly { price?: PositiveOrZeroNumber }[]): PositiveOrZeroNumber {
  let last = 0;
  for (const { price = -1 } of lines) { last = price; }
  return last;
}
export function pairs(lines: readonly (readonly [PositiveOrZeroNumber, number])[]): PositiveOrZeroNumber {
  let largest = 0;
  for (const [price] of lines) { largest = Math.max(largest, price); }
  return largest;
}
export function pairsWrong(lines: readonly (readonly [PositiveOrZeroNumber, number])[]): PositiveOrZeroNumber {
  let last = 0;
  for (const [, note] of lines) { last = note; }
  return last;
}
