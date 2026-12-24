import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export interface Item {
  readonly price: PositiveOrZeroNumber;
}
function price(): PositiveOrZeroNumber {
  return 1;
}
export { price };
export default function lowest(): PositiveOrZeroNumber {
  return 0;
}
export function priceWrong(): PositiveOrZeroNumber {
  return -1;
}
