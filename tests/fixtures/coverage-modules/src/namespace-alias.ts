import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

namespace Prices {
  export namespace Low {
    export function lowest(): PositiveOrZeroNumber {
      return 1;
    }
  }
}
import Low = Prices.Low;
export function read(): PositiveOrZeroNumber {
  return Low.lowest();
}
export function readWrong(): PositiveOrZeroNumber {
  return Low.lowest() - 2;
}
