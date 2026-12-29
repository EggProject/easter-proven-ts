// The first number gets a new value and no other one falls, so no order of the three ends the loop.
import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function refilled(first: PositiveOrZeroInteger, second: PositiveOrZeroInteger, third: PositiveOrZeroInteger): void {
  let one: number = first;
  let two: number = second;
  let three: number = third;
  while (one > 0 || two > 0 || three > 0) {
    if (one > 0) {
      one = one - 1;
    } else if (two > 0) {
      two = two - 1;
    } else {
      one = 8;
    }
  }
}
