import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Priced = { readonly price: PositiveOrZeroNumber };
type Maybe = { readonly price?: PositiveOrZeroNumber };
type Nested = { readonly item: Priced };
type Pair = readonly [PositiveOrZeroNumber, PositiveOrZeroNumber];

export function nested(items: readonly Nested[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ item: { price } }: Nested): number => price);
}

export function nestedWrong(items: readonly Nested[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ item: { price } }: Nested): number => price - 1);
}

export function second(pairs: readonly Pair[]): readonly PositiveOrZeroNumber[] {
  return pairs.map(([, price]: Pair): number => price);
}

export function secondWrong(pairs: readonly Pair[]): readonly PositiveOrZeroNumber[] {
  return pairs.map(([, price]: Pair): number => price - 1);
}

export function standard(items: readonly Maybe[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price = 5 }: Maybe): number => price);
}

export function standardWrong(items: readonly Maybe[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price = 5 }: Maybe): number => price - 1);
}

export function rest(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ ...copy }: Priced): number => copy.price);
}

export function restWrong(items: readonly Priced[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ ...copy }: Priced): number => copy.price - 1);
}

export function lastNested(items: readonly Nested[]): PositiveOrZeroNumber {
  let last: number = 0;
  items.forEach(({ item: { price } }: Nested): void => {
    last = price;
  });
  return last;
}

export function wrongStandardWrong(items: readonly Maybe[]): PositiveOrZeroNumber {
  let last: PositiveOrZeroNumber = 0;
  items.forEach(({ price = -1 }: Maybe): void => {
    last = price;
  });
  return last;
}
