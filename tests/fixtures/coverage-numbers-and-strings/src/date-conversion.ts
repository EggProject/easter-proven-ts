import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function converted(): PositiveOrZeroNumber {
  return new Date(5)[Symbol.toPrimitive]("number");
}
export function instant(): PositiveOrZeroNumber {
  return new Date(5).toTemporalInstant().epochMilliseconds;
}
