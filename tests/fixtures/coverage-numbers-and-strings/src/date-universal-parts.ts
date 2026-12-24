import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function parts(date: Date): PositiveOrZeroNumber {
  const parts = date.getUTCMonth() + date.getUTCDate() + date.getUTCDay() + date.getUTCHours() + date.getUTCMinutes() + date.getUTCSeconds() + date.getUTCMilliseconds();
  return Number.isFinite(parts) ? parts : 0;
}
