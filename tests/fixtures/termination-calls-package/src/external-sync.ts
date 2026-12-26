import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { spin } from "slow-package";
export function f(): PositiveOrZeroNumber {
  spin();
  return 1;
}
