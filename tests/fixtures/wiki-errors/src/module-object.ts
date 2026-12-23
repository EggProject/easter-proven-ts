import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

const kept: Item = { price: 1 };

function clearPlain(target: { price: number }): void {
  target.price = 0;
}

function clearItem(target: Item): void {
  target.price = 0;
}

export function clearKept(): void {
  clearPlain(kept);
}

export function clearKeptItem(): void {
  clearItem(kept);
}
