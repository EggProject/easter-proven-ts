import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): "made" { void shared.price; return "made"; }
export function use(): PositiveOrZeroNumber { return wrong(shared); }
function wrong(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  const Made = class { [spoil()](): void { } };
  return product.price - 5;
}
