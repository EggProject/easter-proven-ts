import type { PositiveNumber } from "@easter-proven-ts/types";

export function ofTheObjectWrong(): PositiveNumber {
  const own: { readonly valueOf?: () => object } = {};
  return own.valueOf === undefined ? 1 : -1;
}

export function ofTheObject(): PositiveNumber {
  const own: { readonly price?: number } = {};
  return own.price === undefined ? 1 : -1;
}
