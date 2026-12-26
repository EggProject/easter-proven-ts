import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): void { shared.price = 0; }
function* make(): Generator<[number, number], undefined> { spoil(); yield [1, 2]; }
type Loudly = ReturnType<typeof make>;
function run(loud: Loudly): void { let one: any; [one] = loud as any; }
export function wrong(product: Box, loud: Loudly): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(loud);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, make()); }
