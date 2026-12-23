import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function untracked(raw: string): number {
  return Number(raw);
}

// Each function loses the fact it started with: never a false proof.

export function reassignedUntracked(value: PositiveOrZeroNumber, raw: string): PositiveOrZeroNumber {
  let current = value;
  current = untracked(raw);
  return current;
}

export function assignedInLoop(value: PositiveOrZeroNumber, count: number): PositiveOrZeroNumber {
  let current = value;
  for (let index = 0; index < count; index++) {
    current = current - 1;
  }
  return current;
}

export function mutatedArray(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value];
  values.push(-1);
  return values[0];
}

export function assignedInNestedFunction(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let current = value;
  const reset = (): void => {
    current = -1;
  };
  reset();
  return current;
}

export function indexNotProven(value: PositiveOrZeroNumber, index: number): PositiveOrZeroNumber {
  const values = [value];
  return values[index];
}
