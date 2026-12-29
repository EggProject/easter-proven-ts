// Three numbers that fall one after the other: no pair of them ends the loop.
import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function threeInOrder(first: PositiveOrZeroInteger, second: PositiveOrZeroInteger, third: PositiveOrZeroInteger): void {
  let one: number = first;
  let two: number = second;
  let three: number = third;
  while (one > 0 || two > 0 || three > 0) {
    if (one > 0) {
      one = one - 1;
    } else if (two > 0) {
      two = two - 1;
    } else {
      three = three - 1;
    }
  }
}

// The last number refills the first one, and falls each time.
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
      three = three - 1;
      one = 8;
    }
  }
}
