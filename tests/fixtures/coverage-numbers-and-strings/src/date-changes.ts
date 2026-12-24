import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  const date = new Date(5);
  date.setTime(1);
  date.setFullYear(2000);
  date.setMonth(1);
  date.setDate(1);
  date.setHours(1);
  date.setMinutes(1);
  date.setSeconds(1);
  date.setMilliseconds(1);
  date.setUTCFullYear(2000);
  date.setUTCMonth(1);
  date.setUTCDate(1);
  date.setUTCHours(1);
  date.setUTCMinutes(1);
  date.setUTCSeconds(1);
  return date.setUTCMilliseconds(1);
}
