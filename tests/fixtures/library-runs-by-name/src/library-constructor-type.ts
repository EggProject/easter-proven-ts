import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Loud extends Map<string, number> { constructor() { super(); shared.price = 0; } }
function run(Kind: MapConstructor): void { new Kind(); }
export function wrong(product: Box, Kind: MapConstructor): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(Kind);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, Loud as unknown as MapConstructor); }
