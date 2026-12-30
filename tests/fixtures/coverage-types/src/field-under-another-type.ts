import type { PositiveNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveNumber;
}

function made(): Item {
  return { price: 1 };
}

export class Shop {
  item = made();
}

export function throughAnotherNameWrong(): Shop {
  const opened = new Shop();
  const other: { item: { price: number } } = opened;
  other.item.price = -1;
  return opened;
}
