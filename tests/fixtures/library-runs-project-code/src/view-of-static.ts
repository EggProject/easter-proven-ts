import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface View { readonly price: number }
class Item { price: number = 5; static view(item: Item): View { return item; } }
export function use(): PositiveOrZeroNumber {
  const item = new Item();
  const seen = Item.view(item);
  if (seen.price !== 5) { return 0; }
  item.price = 0;
  return seen.price - 5;
}
