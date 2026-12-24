import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function position(name: string): PositiveOrZeroNumber {
  return name.indexOf("a") + 1;
}
export function lastPosition(name: string): PositiveOrZeroNumber {
  return name.lastIndexOf("a") + 1;
}
