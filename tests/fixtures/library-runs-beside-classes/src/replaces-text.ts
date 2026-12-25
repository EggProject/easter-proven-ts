import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
const letters = /[a-z]/gu;
function run(name: string): string {
  return name.trim().replace(/\s+/gu, " ").replace(letters, "x").split(",").join(";");
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run("a b");
  return product.price - 5;
}
