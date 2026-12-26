import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Prices = number[];
interface Item {
  price: number;
}
interface PricedItem {
  price: PositiveOrZeroNumber;
}

export function mappedWrong(prices: Prices): PositiveOrZeroNumber {
  if (!prices.every((price: number): boolean => price >= 0 && price <= 9)) {
    return 0;
  }
  const raised = prices.map(
    (price: number): number => (prices[1] = -1) + price + 1,
  );
  let last = 0;
  for (const price of raised) {
    last = price;
  }
  return last;
}
export function filteredWrong(prices: Prices): PositiveOrZeroNumber {
  if (!prices.every((price: number): boolean => price >= 0 && price <= 9)) {
    return 0;
  }
  const kept = prices.filter((price: number): boolean => {
    prices[1] = -1;
    return price === -1;
  });
  const first = kept[0];
  return first === undefined ? 0 : first;
}
export function everyWrong(prices: Prices): PositiveOrZeroNumber {
  const second = prices[1];
  if (second === undefined) {
    return 0;
  }
  const areSmall = prices.every(
    (price: number): boolean =>
      (prices[1] = 1) === 1 && price >= 0 && price <= 9,
  );
  return areSmall ? second : 0;
}
export function passedWrong(prices: Prices): number {
  if (!prices.every((price: number): boolean => price >= 0 && price <= 9)) {
    return 0;
  }
  return prices.map((price: PositiveOrZeroNumber): number => {
    prices[1] = -1;
    return price;
  }).length;
}
export function sortedWrong(items: Item[]): number {
  if (
    !items.every((item: Item): boolean => item.price >= 0 && item.price <= 9)
  ) {
    return 0;
  }
  return items.toSorted((left: PricedItem, right: PricedItem): number => {
    items.forEach((item: Item): void => {
      item.price = -1;
    });
    return left.price - right.price;
  }).length;
}
export function onlyRead(prices: Prices): PositiveOrZeroNumber {
  const small = prices.filter(
    (price: number): boolean => price >= 0 && price <= 9,
  );
  const doubled = small.map((price: number): number => price * 2);
  const first = doubled[0];
  return first === undefined ? 0 : first;
}
export function checkedElements(
  prices: PositiveOrZeroNumber[],
  seen: number[],
): PositiveOrZeroNumber {
  const kept = prices.filter((price: PositiveOrZeroNumber): boolean => {
    seen.push(price);
    return price > 1;
  });
  const first = kept[0];
  return first === undefined ? 0 : first;
}
export function sortedAndCounted(prices: Prices, seen: number[]): number {
  if (!prices.every((price: number): boolean => price >= 0 && price <= 9)) {
    return 0;
  }
  return prices.toSorted(
    (left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): number => {
      seen.push(left);
      return left - right;
    },
  ).length;
}
