import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: number };
type Priced = { readonly price: PositiveOrZeroNumber };

export function pricesOf(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price }: Priced): number => price);
}

export function known(items: readonly Item[]): readonly Priced[] {
  return items.filter(({ price }: Item): boolean => Number.isFinite(price) && price >= 0);
}

export function firstKnown(items: readonly Item[]): Priced | undefined {
  return items.find(({ price }: Item): boolean => Number.isFinite(price) && price >= 0);
}

export function allKnown(items: readonly Item[]): readonly Priced[] {
  if (!items.every(({ price }: Item): boolean => Number.isFinite(price) && price >= 0)) {
    return [];
  }
  return items;
}

export function noneUnknown(items: readonly Item[]): readonly Priced[] {
  if (items.some(({ price }: Item): boolean => !Number.isFinite(price) || price < 0)) {
    return [];
  }
  return items;
}

export function renamed(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price: amount }: Priced): number => amount);
}

export function lowest(items: readonly Priced[]): PositiveOrZeroNumber {
  return items.reduce((low: number, { price }: Priced): number => (price < low ? price : low), 5);
}

export function lowestFromTheEnd(items: readonly Priced[]): PositiveOrZeroNumber {
  return items.reduceRight((low: number, { price }: Priced): number => (price < low ? price : low), 5);
}

export function last(items: readonly Priced[]): PositiveOrZeroNumber {
  let price: number = 0;
  items.forEach(({ price: next }: Priced): void => {
    price = next;
  });
  return price;
}

export function listed(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.flatMap(({ price }: Priced): readonly PositiveOrZeroNumber[] => [price]);
}

export function pricesOfWrong(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price }: Priced): number => price - 1);
}

export function knownWrong(items: readonly Item[]): readonly Priced[] {
  return items.filter(({ price }: Item): boolean => Number.isFinite(price));
}

export function firstKnownWrong(items: readonly Item[]): Priced | undefined {
  return items.find(({ price }: Item): boolean => Number.isFinite(price));
}

export function allKnownWrong(items: readonly Item[]): readonly Priced[] {
  if (!items.every(({ price }: Item): boolean => Number.isFinite(price))) {
    return [];
  }
  return items;
}

export function noneUnknownWrong(items: readonly Item[]): readonly Priced[] {
  if (items.some(({ price }: Item): boolean => !Number.isFinite(price))) {
    return [];
  }
  return items;
}

export function lowestWrong(items: readonly Priced[]): PositiveOrZeroNumber {
  return items.reduce((low: number, { price }: Priced): number => (price < low ? price - 1 : low), 5);
}

export function lastWrong(items: readonly Priced[]): PositiveOrZeroNumber {
  let price: number = 0;
  items.forEach(({ price: next }: Priced): void => {
    price = next - 1;
  });
  return price;
}

export function listedWrong(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.flatMap(({ price }: Priced): readonly PositiveOrZeroNumber[] => [price - 1]);
}
