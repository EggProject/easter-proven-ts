import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// The checks have helpers with names of their own, also beside a type of that name.
interface _limit {
  readonly maximum: PositiveOrZeroInteger;
}

export function countTo(limits: _limit, counter: { count: number }): void {
  for (let index = 0; index < limits.maximum; index++) {
    counter.count = index;
  }
}
