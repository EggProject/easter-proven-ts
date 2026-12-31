import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

interface Loose {
  price: number;
}

const saved: Item[] = [];

export function keptPrice(): number {
  const item: Loose = { price: 1 };
  const hidden = item as unknown as number;

  if (item.price >= 0 && Number.isFinite(item.price)) {
    saved.push(item);
  }
  (hidden as unknown as Loose).price = -1;

  return saved[0]?.price ?? 0;
}

export function text(value: unknown): string {
  return value as string;
}

export function lowered(value: string): void {
  (value as unknown as Loose).price = -1;
}
