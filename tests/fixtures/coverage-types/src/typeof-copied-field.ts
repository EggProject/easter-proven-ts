import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function raise(item: Item): void {
  const copy = { ...item };
  const price: typeof copy.price = 5;
  copy.price = price;
}

interface Box<Value> {
  value: Value;
}

export class Holder<Value> {
  private readonly box: Box<Value>;

  public constructor(box: Box<Value>) {
    this.box = box;
  }

  public read(): Value {
    const value: typeof this.box.value = this.box.value;
    return value;
  }
}
