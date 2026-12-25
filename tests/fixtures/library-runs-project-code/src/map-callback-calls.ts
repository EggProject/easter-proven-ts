import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Stock { left: number }
const stock: Stock = { left: 5 };
function take(amount: number): number { stock.left = stock.left - amount; return amount; }
export function use(amounts: number[]): PositiveOrZeroNumber {
  if (stock.left !== 5) { return 0; }
  const taken = amounts.map((amount: number): number => take(amount));
  return stock.left - 5;
}
