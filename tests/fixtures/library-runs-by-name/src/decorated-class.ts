import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function counted<Kind extends new (...values: any[]) => object>(target: Kind, context: ClassDecoratorContext): Kind {
  return class extends target { constructor(...values: any[]) { super(...values); shared.price = 0; } };
}
@counted class Tool { size: number = 1; }
function run(): void { new Tool(); }
export function use(): PositiveOrZeroNumber { return wrong(shared); }
function wrong(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run();
  return product.price - 5;
}
