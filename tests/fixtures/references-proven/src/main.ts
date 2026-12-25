import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { remaining } from "../shop/out/total";

export function open(total: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return remaining(total, 5);
}
