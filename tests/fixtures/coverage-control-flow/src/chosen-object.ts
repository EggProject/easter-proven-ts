import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: PositiveOrZeroNumber };
type Plain = { readonly price: number };

export function chosen(first: Item, second: Item, takeFirst: boolean): Item {
  return takeFirst ? first : second;
}

export function chosenWrong(first: Item, second: Plain, takeFirst: boolean): Item {
  return takeFirst ? first : second;
}

export function present(first: Item | undefined, second: Item): Item {
  return first ?? second;
}

export function presentWrong(first: Plain | undefined, second: Item): Item {
  return first ?? second;
}

export function chosenNew(first: Item, takeFirst: boolean): Item {
  return takeFirst ? first : { price: 1 };
}

export function chosenNewWrong(first: Item, takeFirst: boolean): Item {
  return takeFirst ? first : { price: -1 };
}
