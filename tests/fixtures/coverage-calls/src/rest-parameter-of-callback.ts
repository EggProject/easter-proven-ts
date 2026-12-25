import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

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
