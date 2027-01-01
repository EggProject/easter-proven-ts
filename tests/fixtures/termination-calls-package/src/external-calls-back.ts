import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { again } from "slow-package";
export function f(): PositiveOrZeroNumber {
  again((): void => {
    f();
  });
  return 1;
}
