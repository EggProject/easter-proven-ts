import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Step {
  price: PositiveOrZeroNumber;
  next?: Step;
}

interface SameStep {
  price: PositiveOrZeroNumber;
  next?: SameStep;
}

interface Weak {
  price: number;
  next?: Weak;
}

export function leadsToItself(): Step {
  const step: Step = { price: 5 };
  step.next = step;
  return step;
}

export function inFront(given: Step): Step {
  return { price: 1, next: { price: 2, next: given } };
}

export function ofAnotherType(given: SameStep): Step {
  return given;
}

export function checkedToTheEnd(given: Weak): Step {
  if (!Number.isFinite(given.price) || given.price < 0 || given.next !== undefined) {
    return { price: 0 };
  }
  return given;
}
