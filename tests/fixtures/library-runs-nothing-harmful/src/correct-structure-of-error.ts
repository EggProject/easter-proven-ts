import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Failed { readonly name: string = "Failed"; readonly message: string = ""; toString(): string { void shared.price; return ""; } }
function run(problem: Error): string { return `${problem}`; }
export function wrong(product: Box, problem: Error): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(problem);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, new Failed()); }
