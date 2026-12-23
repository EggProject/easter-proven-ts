import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { imported } from "./imported";

export function reduced(paid: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return imported(paid);
}
