import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lengthOf } from "price-tools";

export function size(text: string): PositiveOrZeroNumber {
  return lengthOf(text);
}

export function sizeWrong(text: string): PositiveOrZeroNumber {
  return lengthOf(text) - 1;
}
