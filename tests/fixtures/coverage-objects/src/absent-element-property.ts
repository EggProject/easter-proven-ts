import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lengthOfSecond(names: readonly string[]): PositiveOrZeroNumber {
  return names[1].length;
}

export function lengthOfTested(names: readonly string[]): PositiveOrZeroNumber {
  const name = names[1];
  return name === undefined ? 0 : name.length;
}

export function lengthOfSecondWrong(names: readonly string[]): PositiveOrZeroNumber {
  return names[1].length - 1;
}

export function priceOfSecond(items: readonly { readonly price: PositiveOrZeroNumber }[]): PositiveOrZeroNumber {
  return items[1].price;
}
