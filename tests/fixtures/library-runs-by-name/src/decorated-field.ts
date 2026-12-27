import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function counted(target: undefined, context: ClassFieldDecoratorContext): (value: number) => number {
  return (value: number): number => { shared.price = 0; return value; };
}
class Tool { @counted size: number = 1; }
function run(): void { new Tool(); }
export function use(): PositiveOrZeroNumber { return wrong(shared); }
function wrong(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run();
  return product.price - 5;
}
