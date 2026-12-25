import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "./lowest.data";

export function price(): PositiveOrZeroNumber {
  return lowest();
}
