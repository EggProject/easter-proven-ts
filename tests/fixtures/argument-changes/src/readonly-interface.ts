import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
type Priced = { readonly price: PositiveOrZeroNumber };
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Sink {
  look(item: Priced): void;
}
class Bad implements Sink {
  look(item: Item): void {
    item.price = 0;
  }
}
const sink: Sink = new Bad();
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  sink.look(item);
  return item.price - 5;
}
