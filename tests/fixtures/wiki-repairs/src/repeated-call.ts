import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function height(angle: number): PositiveOrZeroNumber {
  const sine = Math.sin(angle);
  return sine >= 0 && sine <= 1 ? sine : 0;
}
