import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { limit } from "./exported-constant";
export function read(): PositiveOrZeroNumber {
  return limit;
}
export function readWrong(): PositiveOrZeroNumber {
  return limit - 2;
}
