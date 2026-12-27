import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
class Entry { readonly names: string[] = []; readonly made: Map<string, number> = new Map<string, number>(); count: number = 0; }
class Named extends Entry { readonly name: string = "a"; }
function run(): number {
  const named = new Named();
  named.count += 1;
  return named.count + new Error("a").message.length;
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run();
  return product.price - 5;
}
