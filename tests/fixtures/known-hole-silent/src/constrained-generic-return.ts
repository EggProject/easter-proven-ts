import type { NonNegative } from "@easter-proven-ts/types";

export function lowered<Value extends NonNegative>(amount: Value): Value {
  return (amount - 1) as Value;
}
