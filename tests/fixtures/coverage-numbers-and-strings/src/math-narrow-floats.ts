import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function narrowed(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.fround(Math.min(value, 100)) + Math.f16round(Math.min(value, 100));
}
