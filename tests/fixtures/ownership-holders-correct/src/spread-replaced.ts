import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Order {
  item: Item;
  tags: string[];
}
export function changed(order: Order, save: (order: Order) => void): Order {
  save({ ...order, item: { ...order.item }, tags: [...order.tags] });
  return order;
}
