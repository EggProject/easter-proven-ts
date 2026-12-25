import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export interface Price {
  readonly value: number;
}

export function lowest(): PositiveOrZeroNumber;
