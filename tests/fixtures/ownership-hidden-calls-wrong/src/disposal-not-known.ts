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
const described: PropertyDescriptor = { value: store };
export class Parcel {
  price: PositiveOrZeroNumber = 5;
  declare [Symbol.dispose]: () => void;
}
Object.defineProperty(Parcel.prototype, Symbol.dispose, described);
export function made(parcel: Parcel): PositiveOrZeroNumber {
  {
    using again = parcel;
  }
  spoil();
  return parcel.price;
}
