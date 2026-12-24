import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byAnArrowFunction(): number {
  let price: PositiveOrZeroNumber = 1;
  const lower = (): void => {
    price = -1;
  };
  lower();
  return price;
}
export function byADeclaredFunction(): number {
  let price: PositiveOrZeroNumber = 1;
  function lower(): void {
    price -= 2;
  }
  lower();
  return price;
}
export function byAMethod(): number {
  let price: PositiveOrZeroNumber = 0;
  const till = {
    lower(): void {
      price--;
    },
  };
  till.lower();
  return price;
}
export function byACallback(prices: readonly number[]): number {
  let last: PositiveOrZeroNumber = 1;
  prices.map((price: number): number => {
    last = -1;
    return price;
  });
  return last;
}
export function ofAParameter(price: PositiveOrZeroNumber): number {
  const lower = (): void => {
    price = -1;
  };
  lower();
  return price;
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
export function byAnIndexedForEach(prices: readonly number[]): number {
  let last: PositiveOrZeroNumber = 1;
  prices.forEach((price: number, index: number): void => {
    last = -1;
  });
  return last;
}
export function byAForEachWithAReturn(prices: readonly number[]): number {
  let last: PositiveOrZeroNumber = 1;
  prices.forEach((price: number): void => {
    if (price === 0) {
      return;
    }
    last = -1;
  });
  return last;
}
export function byAFunctionCalledInPlace(): number {
  let last: PositiveOrZeroNumber = 1;
  ((): void => {
    last = -1;
  })();
  return last;
}
