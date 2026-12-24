import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowered(_method: () => number, _context: ClassMethodDecoratorContext): () => number {
  return (): number => {
    return -1;
  };
}
export class Item {
  @lowered
  price(): PositiveOrZeroNumber {
    return 1;
  }
}
