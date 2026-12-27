import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let replaced: PositiveOrZeroNumber[] = [1];

export function writtenInAVariable(): number {
  replaced[0] = -1;
  return replaced[0]!;
}

export function pushedToAVariable(): number {
  replaced.push(-1);
  return replaced[1]!;
}

export function pushedToAVariableRight(): number {
  replaced.push(1);
  return replaced.length;
}

export function ofAnArray(): number {
  const prices: PositiveOrZeroNumber[] = [];
  const add = (): void => {
    prices.push(-1);
  };
  add();
  return prices.length === 0 ? 0 : prices[0]!;
}

export function ofAnElement(prices: PositiveOrZeroNumber[]): void {
  const lower = (): void => {
    prices[0] = -1;
  };
  lower();
}

export function ofAnElementRight(prices: PositiveOrZeroNumber[]): void {
  const lower = (): void => {
    prices[0] = 1;
  };
  lower();
}
