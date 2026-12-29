// The limit comes from a getter or an iterator that can give a larger one in every round.
import type { PositiveInteger } from "@easter-proven-ts/types";

interface Goal {
  readonly steps: PositiveInteger;
}

export function assigned(goal: Goal): void {
  let index: number = 0;
  let last: PositiveInteger = 1;
  while (index < last) {
    ({ steps: last } = goal);
    index += 1;
  }
}

export function inInitializer(goal: Goal): void {
  let index: number = 0;
  let last: PositiveInteger = 1;
  while (index < last) {
    for (const { steps } = goal; last !== steps; ) {
      last = steps;
    }
    index += 1;
  }
}

export function fromIterator(limits: readonly PositiveInteger[]): void {
  let index: number = 0;
  let last: PositiveInteger = 1;
  while (index < last) {
    for (const limit of limits) {
      last = limit;
    }
    index += 1;
  }
}
