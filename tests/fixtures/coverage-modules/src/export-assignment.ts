import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowest(): PositiveOrZeroNumber {
  return 1;
}
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export = {
  lowest,
  kept: need(1),
  lowered: need(-1),
};
