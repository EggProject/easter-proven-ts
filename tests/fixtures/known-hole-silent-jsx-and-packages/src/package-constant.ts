import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { rate } from "price-tools";

export function next(): PositiveOrZeroNumber {
  return rate > 5 ? 0 : 1;
}
