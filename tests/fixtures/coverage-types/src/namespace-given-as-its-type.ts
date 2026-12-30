import type { PositiveNumber } from "@easter-proven-ts/types";

namespace Prices {
  export const first: PositiveNumber = 1;
}

export function prices(): typeof Prices {
  return Prices;
}
