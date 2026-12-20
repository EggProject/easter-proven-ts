import type { NonNegative } from "@ts-contracts/types";

export function untracked(raw: string): number {
  return Number(raw);
}

// Each function loses the fact it started with: never a false proof.

export function reassignedUntracked(x: NonNegative, raw: string): NonNegative {
  let y = x;
  y = untracked(raw);
  return y;
}

export function assignedInLoop(x: NonNegative, n: number): NonNegative {
  let y = x;
  for (let i = 0; i < n; i++) {
    y = y - 1;
  }
  return y;
}

export function mutatedArray(x: NonNegative): NonNegative {
  const xs = [x];
  xs.push(-1);
  return xs[0];
}

export function assignedInNestedFunction(x: NonNegative): NonNegative {
  let y = x;
  const reset = (): void => {
    y = -1;
  };
  reset();
  return y;
}

export function indexNotProven(x: NonNegative, i: number): NonNegative {
  const xs = [x];
  return xs[i];
}
