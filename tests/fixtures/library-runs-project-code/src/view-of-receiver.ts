import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface View { readonly price: number }
class Item { price: number = 5; view(): View { return this; } lower(): void { this.price = 0; } }
export function use(): PositiveOrZeroNumber {
  const item = new Item();
  const seen = item.view();
  if (seen.price !== 5) { return 0; }
  item.lower();
  return seen.price - 5;
}
