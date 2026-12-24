import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import lowest, { price as amount, type Item } from "./module-exports";
import * as prices from "./module-exports";
export function read(): PositiveOrZeroNumber {
  return amount();
}
export function readWrong(): PositiveOrZeroNumber {
  return prices.price() - 2;
}
export function fallback(item: Item): PositiveOrZeroNumber {
  return Math.min(lowest(), item.price);
}
