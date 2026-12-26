import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Step {
  price: PositiveOrZeroNumber;
  next?: Step;
}

interface Weak {
  price: number;
  next?: Weak;
}

export function changedLocal(): Step {
  const step: Step = { price: 5 };
  const weak: Weak = step;
  weak.price = -1;
  return { price: 5, next: step };
}

export function changedDeeper(): Step {
  const step: Step = { price: 5 };
  const weak: Weak = step;
  weak.price = -1;
  return { price: 5, next: { price: 5, next: step } };
}

function lower(weak: Weak): void {
  weak.price = -1;
}

export function changedByAFunction(): Step {
  const step: Step = { price: 5 };
  lower(step);
  return { price: 5, next: step };
}

export function changedParameter(given: Step): Step {
  const weak: Weak = given;
  weak.price = -1;
  return { price: 5, next: given };
}

export function changedPartOfAParameter(given: Step): Step {
  const weak: Weak = given;
  weak.next = { price: -1 };
  return given;
}

export function leadsToItself(): Step {
  const weak: Weak = { price: -5 };
  weak.next = weak;
  return weak;
}

export function checkedOnce(given: Weak): Step {
  if (!Number.isFinite(given.price) || given.price < 0) {
    return { price: 0 };
  }
  return given;
}

export function checkedTwice(given: Weak): Step {
  if (!Number.isFinite(given.price) || given.price < 0) {
    return { price: 0 };
  }
  const next = given.next;
  if (next !== undefined && (!Number.isFinite(next.price) || next.price < 0)) {
    return { price: 0 };
  }
  return given;
}
