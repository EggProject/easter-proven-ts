import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lowered<Value extends PositiveOrZeroNumber>(amount: Value): Value {
  return amount;
}

export function loweredWrong<Value extends PositiveOrZeroNumber>(amount: Value): Value {
  return (amount - 1) as Value;
}
