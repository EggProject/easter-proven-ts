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

export function returnedByASignature(): Maker {
  return Cheap;
}
