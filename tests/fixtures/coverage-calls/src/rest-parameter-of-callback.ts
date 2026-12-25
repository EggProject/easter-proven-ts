import type { NegativeInteger, PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function ofEvery(item: Item, rows: readonly (readonly number[])[]): void {
  const row = rows[0];
  if (row === undefined || !rows.every((...cells: readonly unknown[]): boolean => cells.length === 3)) {
    return;
  }
  if (row.length !== 3) {
    item.price = -1;
  }
}

export function ofFilter(item: Item, rows: readonly (readonly number[])[]): void {
  const row = rows.filter((...cells: readonly unknown[]): boolean => cells.length === 3)[0];
  if (row !== undefined && row.length !== 3) {
    item.price = -1;
  }
}

export function ofFind(item: Item, rows: readonly (readonly number[])[]): void {
  const row = rows.find((...cells: readonly unknown[]): boolean => cells.length === 3);
  if (row !== undefined && row.length !== 3) {
    item.price = -1;
  }
}

export function ofForEach(item: Item, rows: readonly (readonly number[])[]): void {
  if (!rows.every((row: readonly number[]): boolean => row.length === 1)) {
    return;
  }
  rows.forEach((...cells: readonly unknown[]): void => {
    if (cells.length !== 1) {
      item.price = -1;
    }
  });
}

export function ofEveryWithAName(item: Item, rows: readonly (readonly number[])[]): void {
  const row = rows[0];
  if (row === undefined || !rows.every((cells: readonly number[]): boolean => cells.length === 3)) {
    return;
  }
  if (row.length !== 3) {
    item.price = -1;
  }
}

export function ofReduce(steps: readonly { readonly length: NegativeInteger }[]): PositiveOrZeroNumber {
  return steps.reduce((count: number, ...cells: readonly unknown[]): number => (cells.length < 0 ? count : -1), 1);
}

export function ofArguments(): PositiveInteger {
  const kept = [1];
  kept.map(function (value: number): number {
    arguments[2].pop();
    return value;
  });
  return kept.length;
}

export function ofArgumentsInReduce(): PositiveInteger {
  const kept = [1];
  kept.reduce(function (count: number, value: number): number {
    arguments[3].pop();
    return count + value;
  }, 0);
  return kept.length;
}
