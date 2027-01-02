import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// push makes no new array, so it never runs the constructor of this class.
class PriceError extends RangeError {
  constructor(message: string) {
    super(message);
  }
}
export function failing(): never {
  throw new PriceError("too large");
}
export function pushed(value: number): PositiveOrZeroNumber {
  const list: number[] = [];
  list.push(value);
  return 1 - list.length;
}
export function pushedWrong(value: number): PositiveOrZeroNumber {
  const list: number[] = [];
  list.push(value);
  return 0 - list.length;
}
