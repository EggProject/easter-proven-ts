import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Plain = { price: number };

export function namedByADefaultWrong(): number {
  const item: Item = { price: 1 };
  const { plain = item }: { plain?: Plain } = {};
  plain.price = -1;
  return item.price;
}

export function namedByADefault(): number {
  const item: Item = { price: 1 };
  const { plain = item }: { plain?: Plain } = {};
  plain.price = 2;
  return item.price;
}
