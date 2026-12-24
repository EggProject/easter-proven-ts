import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let total: PositiveOrZeroNumber = 1;
  const lower = (): void => {
    total = total + 5;
  };
  lower();
  return total;
}
export function stored(): () => number {
  let total: PositiveOrZeroNumber = 1;
  return (): number => {
    total = total + 5;
    return total;
  };
}
