import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

namespace Prices {
  export const limit: PositiveOrZeroNumber = -1;
}
export function read(): number {
  return Prices.limit;
}
namespace Offers {
  export const limit: PositiveOrZeroNumber = 1;
}
export function counterpart(): number {
  return Offers.limit;
}
