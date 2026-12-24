import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function year(date: Date): PositiveOrZeroNumber {
  const parts = date.getMonth() + date.getDate() + date.getDay() + date.getHours() + date.getMinutes() + date.getSeconds() + date.getMilliseconds();
  return Number.isFinite(parts) ? parts : 0;
}
