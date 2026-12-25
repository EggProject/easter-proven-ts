/** @import { PositiveOrZeroNumber } from "@easter-proven-ts/types" */
/** @typedef {{ price: PositiveOrZeroNumber }} Item */

/** @returns {Item} */
export function item() {
  return { price: 1 };
}

/** @returns {Item} */
export function itemWrong() {
  return { price: -1 };
}
