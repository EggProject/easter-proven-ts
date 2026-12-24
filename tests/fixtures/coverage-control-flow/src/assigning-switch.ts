import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rate(kind: "low" | "high"): PositiveOrZeroNumber {
  let result = 0;
  switch (kind) {
    case "low":
      result = 1;
      break;
    default:
      result = 2;
  }
  return result;
}
