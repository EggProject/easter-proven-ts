import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rate(kind: "low" | "high"): PositiveOrZeroNumber {
  return kind === "low" ? 1 : 2;
}
export function rateWrong(kind: "low" | "high"): PositiveOrZeroNumber {
  return kind === "low" ? -1 : 2;
}
