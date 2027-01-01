import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { stop } from "price-tools";

export function next(count: number | undefined): PositiveOrZeroNumber {
  if (count === undefined) {
    stop();
  }
  return count > 5 ? 0 : 1;
}
