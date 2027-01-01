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

class Fair {
  readonly price: PositiveOrZeroNumber = 1;
}
export function returnedCorrectly(): Maker {
  return Fair;
}
