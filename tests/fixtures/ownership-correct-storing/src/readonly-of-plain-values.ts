import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function control(): PositiveOrZeroNumber {
  return -1;
}

interface Plain {
  price: number;
}

interface Fixed {
  readonly price: number;
}

const saved: Plain[] = [];

function keepFixed(item: Fixed): void {
  saved.push(item);
}

export function run(): number {
  const item: Plain = { price: 5 };
  keepFixed(item);
  return item.price;
}
