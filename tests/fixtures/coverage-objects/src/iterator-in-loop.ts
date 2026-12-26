import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box {
  price: number;
}
class Emptying {
  public readonly box: Box = { price: 5 };
  public *[Symbol.iterator](): Generator<number> {
    this.box.price = -1;
    yield 1;
  }
}

export function iteratorWrong(emptying: Emptying): PositiveOrZeroNumber {
  const box = emptying.box;
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    for (const _value of emptying) {
    }
  }
  return last;
}
