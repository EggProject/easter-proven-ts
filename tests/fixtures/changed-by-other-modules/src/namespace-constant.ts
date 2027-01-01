// The object of a namespace takes a write, too.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export namespace shop {
  export const lowest: number = 1;
  export function named(): PositiveOrZeroNumber { return lowest; }
}
