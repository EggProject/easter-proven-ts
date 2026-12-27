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
export class Labelled {
  price: PositiveOrZeroNumber = 1;
  toString(): string {
    saved.push(this);
    return "label";
  }
}
export function read(item: Labelled): PositiveOrZeroNumber {
  const text = `${item}`;
  spoil();
  return text === "" ? 0 : item.price;
}
