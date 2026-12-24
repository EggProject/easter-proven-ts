import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function time(): PositiveOrZeroNumber {
  return new Date(5).getTime() + new Date(5).valueOf();
}
export function epoch(): PositiveOrZeroNumber {
  return Date.UTC(1970, 0) + Date.parse("1970-01-01T00:00:00Z");
}
export function years(): PositiveOrZeroNumber {
  return new Date(5).getFullYear() + new Date(5).getUTCFullYear();
}
export function offset(date: Date): PositiveOrZeroNumber {
  const minutes = date.getTimezoneOffset();
  return Number.isFinite(minutes) && minutes >= 0 ? minutes : 0;
}
