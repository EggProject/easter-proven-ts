import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rate(kind: "low" | "middle" | "high"): PositiveOrZeroNumber {
  switch (kind) {
    case "low":
    case "middle":
      return 1;
    default:
      return 2;
  }
}
export function rateWrong(kind: "low" | "middle" | "high"): PositiveOrZeroNumber {
  switch (kind) {
    case "low":
    case "middle":
      return -1;
    default:
      return 2;
  }
}
