import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import prices = require("./export-assignment");
export function read(): PositiveOrZeroNumber {
  return prices.lowest();
}
export function readWrong(): PositiveOrZeroNumber {
  return prices.lowest() - 2;
}
