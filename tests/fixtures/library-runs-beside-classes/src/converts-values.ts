import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(price: number, date: Date, numbers: number[]): string {
  return `${price.toFixed(2)} ${date.toISOString()} ${date} ${String(date)} ${numbers.join(",")} ${Math.max(...numbers)}`;
}
export function use(product: Box, price: number, date: Date, numbers: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(price, date, numbers);
  return product.price - 5;
}
