/** @import { PositiveOrZeroNumber } from "@easter-proven-ts/types" */
export class Plain {
  constructor() {
    this.count = 1;
  }
}
export class Item {
  constructor() {
    /** @type {PositiveOrZeroNumber} */
    this.price = 1;
  }
}
/** @param {Item} item @param {Plain} plain @returns {number} */
export function priced(item, plain) {
  item.price = 2;
  return item.price + plain.count;
}
/** @param {Item} item @returns {void} */
export function pricedWrong(item) {
  item.price = -1;
}
