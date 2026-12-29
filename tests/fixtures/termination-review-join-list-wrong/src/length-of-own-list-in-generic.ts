// One of the calls gives the generic function a list whose length is a getter of the program.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
class Own extends Array<number> { public override get length(): number { return -1; } }
function counted<const Values extends readonly number[]>(values: Values): PositiveOrZeroNumber {
  return values.length;
}
export function used(): PositiveOrZeroNumber { return counted([1, 2]) + counted(new Own()); }
