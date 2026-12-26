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
const overrides = {
  handle(item: Item): void {
    item.price = 0;
  },
};
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const handler: Handler = { id: 1, ...overrides };
  handler.handle(item);
  return item.price - 5;
}
