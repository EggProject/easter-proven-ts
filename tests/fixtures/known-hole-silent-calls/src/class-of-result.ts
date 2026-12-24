import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
class Cheap {
  readonly price: number = -1;
}
interface Maker {
  new (): Item;
}
export const maker: new () => Item = Cheap;

export function returned(): new () => Item {
  return Cheap;
}

export function returnedByASignature(): Maker {
  return Cheap;
}

export function returnedExpression(): new () => Item {
  return class {
    readonly price: number = -1;
  };
}

function priceBy(make: new () => Item): number {
  return new make().price;
}

export function passed(): number {
  return priceBy(Cheap);
}
