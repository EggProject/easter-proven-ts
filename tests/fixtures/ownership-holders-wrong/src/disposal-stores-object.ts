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
export class Session {
  price: PositiveOrZeroNumber = 1;
  [Symbol.dispose](): void {
    saved.push(this);
  }
}
export function read(item: Session): PositiveOrZeroNumber {
  {
    using open = item;
  }
  spoil();
  return item.price;
}
