import type { NonEmptyString } from "@easter-proven-ts/types";

export function label(name: string, price: number): NonEmptyString {
  return `item ${name} costs ${price}`;
}
export function plain(): NonEmptyString {
  return `tea`;
}

export function priceText(price: number): NonEmptyString {
  return `${price}`;
}

export function answer(accepted: boolean): NonEmptyString {
  return `${accepted}`;
}

export function joinedWrong(first: string, second: string): NonEmptyString {
  return `${first}${second}`;
}

export function optionalText(text: string | undefined): NonEmptyString {
  return `${text}`.length === 0 ? "empty" : `${text}`;
}
