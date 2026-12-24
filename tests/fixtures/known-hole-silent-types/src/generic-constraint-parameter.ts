import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function count<Value extends PositiveOrZeroNumber>(value: Value): string {
  return value >= 0 ? "count" : "impossible";
}
