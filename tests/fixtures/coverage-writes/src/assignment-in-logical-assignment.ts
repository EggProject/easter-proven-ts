import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(value: number | undefined): PositiveOrZeroNumber {
  let last: number = -1;
  let kept = value;
  kept ??= last = 1;
  return value === undefined ? last : 0;
}
export function nullishWrong(value: number | undefined): PositiveOrZeroNumber {
  let last: number = -1;
  let kept = value;
  kept ??= last = 1;
  return last;
}
export function andWrong(value: number): PositiveOrZeroNumber {
  let last: number = -1;
  let kept = value;
  kept &&= last = 1;
  return last;
}
export function orWrong(value: number): PositiveOrZeroNumber {
  let last: number = -1;
  let kept = value;
  kept ||= last = 1;
  return last;
}
