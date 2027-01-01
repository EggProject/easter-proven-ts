import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

interface Loose {
  price: number;
}

const later: ((value: number) => void)[] = [];

class Late {
  forEach(callback: (value: number) => void): void {
    later.push(callback);
  }
}

const saved: Item[] = [];

export function keep(): void {
  const list: number[] = new Late() as unknown as number[];
  const item: Loose = { price: 1 };

  list.forEach((_one: number): void => {
    item.price = -1;
  });

  if (item.price >= 0 && Number.isFinite(item.price)) {
    saved.push(item);
  }
}

export function priceAfterTheCallback(): number {
  for (const callback of [...later]) {
    callback(0);
  }

  return saved[0]?.price ?? 0;
}
