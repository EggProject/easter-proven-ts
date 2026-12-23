import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byKind(kind: string, amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  switch (kind) {
    case "double":
      return amount / 2;
    default:
      return amount;
  }
}

export function byKindWrong(kind: string, amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  switch (kind) {
    case "negate":
      return -amount - 1;
    default:
      return amount;
  }
}
