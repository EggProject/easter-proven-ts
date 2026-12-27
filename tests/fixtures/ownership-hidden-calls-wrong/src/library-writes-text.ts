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
export interface Parcel {
  price: PositiveOrZeroNumber;
  toString(): string;
}
export function parcel(): Parcel {
  return {
    price: 5,
    toString(): string {
      saved.push(this);
      return "parcel";
    },
  };
}
export function joined(given: Parcel): PositiveOrZeroNumber {
  const text = [given].join(", ");
  spoil();
  return given.price;
}
export function sorted(given: Parcel): PositiveOrZeroNumber {
  const all = [given].sort();
  spoil();
  return given.price;
}
function named(given: Parcel): string {
  return String(given);
}
export function converted(given: Parcel): PositiveOrZeroNumber {
  const text = named(given);
  spoil();
  return given.price;
}
