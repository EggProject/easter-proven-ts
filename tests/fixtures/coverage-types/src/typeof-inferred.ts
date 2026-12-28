import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
function makeItem(): Item {
  return { price: 1 };
}
const sample = makeItem();
export function item(): typeof sample {
  return { price: 1 };
}
export function itemWrong(): typeof sample {
  return { price: -1 };
}
