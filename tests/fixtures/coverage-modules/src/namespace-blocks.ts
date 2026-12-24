import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

namespace Prices {
  export function lowest(): PositiveOrZeroNumber {
    return 1;
  }
}
namespace Prices {
  export function second(): PositiveOrZeroNumber {
    return lowest();
  }
}
export function read(): PositiveOrZeroNumber {
  return Prices.second();
}
export function readWrong(): PositiveOrZeroNumber {
  return Prices.lowest() - 2;
}
