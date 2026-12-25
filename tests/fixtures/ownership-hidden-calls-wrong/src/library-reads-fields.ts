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
  readonly label: string;
}
export function parcel(): Parcel {
  return {
    price: 5,
    get label(): string {
      saved.push(this);
      return "parcel";
    },
  };
}
export function values(given: Parcel): PositiveOrZeroNumber {
  const all = Object.values(given);
  spoil();
  return given.price;
}
export function text(given: Parcel): PositiveOrZeroNumber {
  const written = JSON.stringify(given);
  spoil();
  return given.price;
}
export function reflected(given: Parcel): PositiveOrZeroNumber {
  const label: unknown = Reflect.get(given, "label");
  spoil();
  return given.price;
}
function clone(given: Parcel): void {
  const copy: unknown = structuredClone(given);
}
export function cloned(given: Parcel): PositiveOrZeroNumber {
  clone(given);
  spoil();
  return given.price;
}
