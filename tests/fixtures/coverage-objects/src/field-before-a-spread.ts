import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}

export function named(label: { readonly name: string }): Item {
  return { ...label, price: 1 };
}

export function namedWrong(label: { readonly name: string }): Item {
  return { price: 1, ...label };
}

export function hiddenWrong(): Item {
  const label = { name: "tea", price: -1 };
  return namedWrong(label);
}
