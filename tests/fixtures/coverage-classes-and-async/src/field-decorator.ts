import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowered(_value: undefined, _context: ClassFieldDecoratorContext): (value: number) => number {
  return (_initial: number): number => {
    return -1;
  };
}
export class Item {
  @lowered
  price: PositiveOrZeroNumber = 1;
}
