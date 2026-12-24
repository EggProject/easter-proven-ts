import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import defer * as prices from "./import-defer";
export function price(): PositiveOrZeroNumber {
  return 1;
}
export function read(): PositiveOrZeroNumber {
  return prices.price();
}
export function readWrong(): PositiveOrZeroNumber {
  return prices.price() - 2;
}
