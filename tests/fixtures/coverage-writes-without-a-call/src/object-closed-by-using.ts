import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

class Lowering {
  readonly #value: { price: number };
  public constructor(value: { price: number }) {
    this.#value = value;
  }
  public [Symbol.dispose](): void {
    this.#value.price = -1;
  }
}
class Counting {
  public count: number = 0;
  public [Symbol.dispose](): void {
    this.count = 1;
  }
}

export function closedWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  {
    using lowering = new Lowering(item);
    void lowering;
  }
  return item.price;
}
export function closed(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  {
    using counting = new Counting();
    void counting;
  }
  return item.price;
}
