import type { NonEmptyString } from "@easter-proven-ts/types";

export function label(name: string, price: number): NonEmptyString {
  return `item ${name} costs ${price}`;
}
export function plain(): NonEmptyString {
  return `tea`;
}
