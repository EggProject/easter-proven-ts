import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import * as market from "./replaced-constant";
export const lowest: number = 1;
export const untouched: number = 1;
export function readWrong(): PositiveOrZeroNumber {
  return lowest;
}
export function read(): PositiveOrZeroNumber {
  return untouched;
}
(market as { lowest: number }).lowest = -1;
