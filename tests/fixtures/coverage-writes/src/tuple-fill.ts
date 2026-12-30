import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function raised(pair: [PositiveOrZeroNumber, number]): void {
  pair.fill(1);
}

export function loweredWrong(pair: [PositiveOrZeroNumber, string]): void {
  pair.fill(-1);
}
