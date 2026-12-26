import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  copy?: Loose;
  price: PositiveOrZeroNumber;
}

type Loose = Item & Record<string, unknown>;

interface Tea extends Loose {
  name: string;
}

export function tea(): Tea {
  return { name: "tea", price: 1 };
}

export function teaWrong(): Tea {
  return { name: "tea", price: -1 };
}

export function copiedWrong(item: Item): void {
  item.copy = { price: -1 };
}
