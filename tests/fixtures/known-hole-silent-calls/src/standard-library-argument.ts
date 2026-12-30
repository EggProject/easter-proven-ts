import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function settled(): Promise<number> {
  return Promise.resolve<PositiveOrZeroNumber>(-1);
}

export function newArray(): readonly number[] {
  return new Array<PositiveOrZeroNumber>(-1, -2);
}
