import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(numbers: number[]): number[] {
  const found: number[] = numbers.map((one: number): number => one + 1);
  const kept = found.filter((one: number): boolean => one > 0).concat([2]).slice(1);
  kept.forEach((one: number): void => { void one; });
  const total = kept.reduce((sum: number, one: number): number => sum + one, 0);
  return [...kept, total].sort((left: number, right: number): number => left - right);
}
export function use(product: Box, numbers: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(numbers);
  return product.price - 5;
}
