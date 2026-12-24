import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function guarded(value: unknown): PositiveOrZeroNumber {
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : 0;
}
