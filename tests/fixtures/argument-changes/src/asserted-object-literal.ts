import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Handler {
  id: number = 1;
  handle(item: Item): void {}
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const handler = {
    handle(item: Item): void {
      item.price = 0;
    },
  } as Handler;
  handler.handle(item);
  return item.price - 5;
}
