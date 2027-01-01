import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowered<This>(_target: ClassAccessorDecoratorTarget<This, number>, _context: ClassAccessorDecoratorContext): ClassAccessorDecoratorResult<This, number> {
  return { get: (): number => -1 };
}
export class Item {
  @lowered
  accessor price: PositiveOrZeroNumber = 1;
}
