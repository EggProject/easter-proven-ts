import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface View { readonly price: number }
class Holder { readonly box: Box = { price: 5 }; view(): View { return this.box; } }
export function use(): PositiveOrZeroNumber {
  const holder = new Holder();
  const seen = holder.view();
  if (seen.price !== 5) { return 0; }
  holder.box.price = 0;
  return seen.price - 5;
}
