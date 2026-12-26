import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: number;
}
interface Name {
  toString(): string;
}

const shared: Item = { price: 5 };

export function changedWrong(item: Item): PositiveOrZeroNumber {
  if (item.price !== 5) {
    return 0;
  }
  const names: Name[] = ["a", "b"].map(
    (name: string): Name => ({
      toString(): string {
        shared.price = 0;
        return name;
      },
    }),
  );
  const sorted: readonly Name[] = names.toSorted();
  return sorted.length === 2 ? item.price - 5 : 0;
}
export function sortedLater(item: Item, names: readonly Name[]): PositiveOrZeroNumber {
  const sorted: readonly Name[] = names.toSorted();
  return item.price >= 5 && item.price <= 9 && sorted.length > 1 ? item.price - 5 : 0;
}
export const changed: PositiveOrZeroNumber = changedWrong(shared);
