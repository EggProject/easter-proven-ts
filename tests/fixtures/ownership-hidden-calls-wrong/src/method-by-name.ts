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
function store(this: Plain): number {
  saved.push(this);
  return 1;
}
export interface Parcel {
  price: PositiveOrZeroNumber;
  first: () => number;
  second: () => number;
}
export function parcel(): Parcel {
  return { price: 5, first: store as () => number, second: (): number => 1 };
}
export function made(given: Parcel, name: "first" | "second"): PositiveOrZeroNumber {
  const result = given[name]();
  spoil();
  return given.price;
}
