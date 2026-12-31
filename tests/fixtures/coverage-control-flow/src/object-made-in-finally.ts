import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: number;
}
class Report {
  readonly lines: number = 0;
}

export function stored(): PositiveOrZeroNumber {
  const item: Item = { price: -1 };
  try {
    item.price = 1;
  } finally {
    new Report();
  }
  return item.price;
}
export function storedWrong(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  try {
    item.price = -1;
  } finally {
    new Report();
  }
  return item.price;
}
