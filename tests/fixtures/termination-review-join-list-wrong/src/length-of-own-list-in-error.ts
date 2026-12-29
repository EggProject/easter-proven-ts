// The list of the error is another one than the one that its constructor made.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
class Own extends Array<number> { public override get length(): number { return -1; } }
export function counted(): PositiveOrZeroNumber {
  const failure = new AggregateError([1]);
  failure.errors = new Own();
  return failure.errors.length;
}
