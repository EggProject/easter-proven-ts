import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowest(): PositiveOrZeroNumber {
  return lowest.limit;
}
namespace lowest {
  export const limit: PositiveOrZeroNumber = 1;
}
export function read(): PositiveOrZeroNumber {
  return lowest();
}
