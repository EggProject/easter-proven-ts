import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
export class Measured {
  price: PositiveOrZeroNumber = 1;
  get measuredSize(): number {
    saved.push(this);
    return 1;
  }
}
export function read(item: Measured): PositiveOrZeroNumber {
  if (item.measuredSize > 4) {
    return 0;
  }
  spoil();
  return item.price;
}
