import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowered(_target: ClassAccessorDecoratorTarget<Item, number>, _context: ClassAccessorDecoratorContext): ClassAccessorDecoratorResult<Item, number> {
  return { get: (): number => -1 };
}
export class Item {
  @lowered
  accessor price: PositiveOrZeroNumber = 1;
}
