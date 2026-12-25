import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Parcel {
  price: PositiveOrZeroNumber;
  readonly label: string;
  toString(): string;
}
export function parcel(): Parcel {
  return {
    price: 5,
    get label(): string {
      return "parcel";
    },
    toString(): string {
      return "parcel";
    },
  };
}
export function read(given: Parcel): number {
  const values = Object.values(given);
  const written = JSON.stringify(given);
  const label: unknown = Reflect.get(given, "label");
  const copy: unknown = structuredClone(given);
  const text = String(given) + [given].join(", ");
  given.price = 3;
  return values.length + text.length;
}
