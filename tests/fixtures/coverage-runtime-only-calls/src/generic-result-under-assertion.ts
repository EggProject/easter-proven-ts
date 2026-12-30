import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function raised<Value extends PositiveOrZeroNumber>(value: Value): Value {
  return (value + 10) as Value;
}

export function rest(): PositiveOrZeroNumber {
  return 5 - raised(1);
}
