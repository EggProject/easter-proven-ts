import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Prices {
  *[Symbol.iterator](): Generator<PositiveOrZeroNumber> {
    yield 1;
  }
}
export function last(): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  for (const price of new Prices()) {
    found = price;
  }
  return found;
}
