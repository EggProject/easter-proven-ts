import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rate(kind: "low" | "high"): PositiveOrZeroNumber {
  if (kind === "low") {
    return 1;
  }
  if (kind === "high") {
    return 2;
  }
  const missing: never = kind;
  return missing;
}
