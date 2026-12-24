import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  readonly price: PositiveOrZeroNumber = 1;
  read(): PositiveOrZeroNumber {
    return this.price;
  }
}
export function detached(): PositiveOrZeroNumber {
  const { read } = new Item();
  return read.call({ price: 1 } as Item);
}
