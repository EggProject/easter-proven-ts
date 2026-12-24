import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

enum Answer {
  No = 0,
  Yes = "yes",
}
export function no(): PositiveOrZeroNumber {
  return Answer.No;
}
