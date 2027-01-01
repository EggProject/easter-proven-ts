import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowered(_getter: () => number, _context: ClassGetterDecoratorContext): () => number {
  return (): number => {
    return -1;
  };
}
export class Item {
  @lowered
  get price(): PositiveOrZeroNumber {
    return 1;
  }
}
