import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(box: Box): number {
  const copy = { ...box, name: "a" };
  const { price, ...rest } = copy;
  return price + Object.keys(rest).length + ("name" in rest ? 1 : 0);
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run({ price: 1 });
  return product.price - 5;
}
