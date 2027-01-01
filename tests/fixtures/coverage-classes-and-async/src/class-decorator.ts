import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function replaced<Target extends new () => object>(_target: Target, _context: ClassDecoratorContext): Target {
  return class {
    readonly price: number = -1;
  } as unknown as Target;
}
@replaced
export class Item {
  readonly price: PositiveOrZeroNumber = 1;
}
