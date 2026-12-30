import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function limited(_limit: PositiveOrZeroNumber): (method: () => number, context: ClassMethodDecoratorContext) => void {
  return (): void => {};
}
export function price(): number {
  class Item {
    @limited(-1)
    price(): number {
      return 1;
    }
  }
  return new Item().price();
}
export function counterpart(): number {
  class Item {
    @limited(1)
    price(): number {
      return 1;
    }
  }
  return new Item().price();
}
