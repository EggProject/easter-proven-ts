/** @import { PositiveOrZeroNumber } from "@easter-proven-ts/types" */

/** @template Type */
export class Box {
  /** @param {Type} held */
  constructor(held) {
    this.held = held;
  }
}
/** @param {Box<number>} box @returns {Box<PositiveOrZeroNumber>} */
export function relabelledWrong(box) {
  return box;
}
