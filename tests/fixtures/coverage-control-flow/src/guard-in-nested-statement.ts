import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function inALabelledBlock(price: number): PositiveOrZeroNumber {
  tested: {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  }
  return price;
}
export function inTheBodyOfADo(price: number): PositiveOrZeroNumber {
  do {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  } while (false);
  return price;
}
export function inALabelledBlockWrong(price: number): PositiveOrZeroNumber {
  tested: {
    if (price === -1) {
      break tested;
    }
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  }
  return price;
}
export function inTheBodyOfADoWrong(price: number): PositiveOrZeroNumber {
  do {
    if (price === -1) {
      continue;
    }
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  } while (false);
  return price;
}
