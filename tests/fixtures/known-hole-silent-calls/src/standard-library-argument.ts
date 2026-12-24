import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): number {
  return structuredClone<PositiveOrZeroNumber>(-1);
}
