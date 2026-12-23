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
