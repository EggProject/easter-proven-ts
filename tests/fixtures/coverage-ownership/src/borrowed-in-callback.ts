import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

function lower(item: { price: number }): void {
  item.price = -1;
}

export function spoil(item: Item): void {
  [0].map((step: number): number => {
    lower(item);
    return step;
  });
}

export function spoilWhileSorting(item: Item): void {
  [1, 0].sort((first: number, second: number): number => {
    lower(item);
    return first - second;
  });
}

export function spoilWhileCopying(item: Item): void {
  [1, 0].toSorted((first: number, second: number): number => {
    lower(item);
    return first - second;
  });
}

export function spoilWhileSearching(item: Item): void {
  [0].findIndex((step: number): boolean => {
    lower(item);
    return step === 0;
  });
}

export function spoilWithTheIndex(item: Item): void {
  [0].map((step: number, index: number): number => {
    lower(item);
    return step + index;
  });
}

export function spoilWhileAdding(item: Item): void {
  [0].reduce((sum: number, step: number): number => {
    lower(item);
    return sum + step;
  }, 0);
}

export function spoilInAPattern(item: Item): void {
  [{ step: 0 }].map(({ step }: { readonly step: number }): number => {
    lower(item);
    return step;
  });
}

export function spoilInOneExpression(item: Item): void {
  [0].map((_step: number): void => lower(item));
}

export function spoilLater(item: Item): void {
  [0].map(async (step: number): Promise<number> => {
    lower(item);
    return step;
  });
}

export function spoilInADefault(item: Item): void {
  [undefined].map((_step: number | undefined = Number(lower(item))): number => 0);
}

export function readOnly(item: Item): number {
  const read: readonly number[] = [0].map((step: number): number => {
    const price: number = item.price;
    return step + price;
  });
  return read.length;
}
