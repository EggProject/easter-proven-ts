import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function now(): PositiveOrZeroNumber {
  return Date.now();
}

export function nowGuarded(): PositiveOrZeroNumber {
  const time = Date.now();
  return time >= 0 ? time : 0;
}
