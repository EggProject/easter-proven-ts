import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price?: number;
}
let limit: number = 1;
export function setLimit(value: number): void {
  limit = value;
}
export function untouchedWrong(
  item: Item,
  isOpen: () => boolean,
  act: () => void,
): PositiveOrZeroNumber {
  const price: number | undefined = item.price;
  if (isOpen()) {
    act();
  }
  return price === undefined ? -1 : 0;
}
export function untouchedByMemberWrong(
  item: Item,
  flags: { readonly [name: string]: boolean },
  act: () => void,
): PositiveOrZeroNumber {
  const price: number | undefined = item.price;
  if (flags["open"]) {
    act();
  }
  if (price === undefined) {
    return -1;
  }
  return 0;
}
export function untouchedByRandomWrong(
  item: Item,
  act: () => void,
): PositiveOrZeroNumber {
  const price: number | undefined = item.price;
  if (Math.random() > 0.5) {
    act();
  }
  return price === undefined ? -1 : 0;
}
export function untouchedByVariableWrong(
  item: Item,
  act: () => void,
): PositiveOrZeroNumber {
  const price: number | undefined = item.price;
  if (limit > 3) {
    act();
  }
  return price === undefined ? -1 : 0;
}
export function present(
  first: number,
  second: number,
  act: () => void,
): PositiveOrZeroNumber {
  const nothing = undefined;
  if (first > 1) {
    act();
  }
  return second === nothing ? -1 : 0;
}
export function comparedWithNothingWrong(
  first: number,
  item: Item,
  act: () => void,
): PositiveOrZeroNumber {
  const nothing: undefined = undefined;
  const price: number | undefined = item.price;
  if (first > 1) {
    act();
  }
  if (price === nothing) {
    return -1;
  }
  return 0;
}
export function comparedWithNothing(
  first: number,
  item: { price?: PositiveOrZeroNumber },
  act: () => void,
): PositiveOrZeroNumber {
  const nothing: undefined = undefined;
  const price: PositiveOrZeroNumber | undefined = item.price;
  if (first > 1) {
    act();
  }
  if (price === nothing) {
    return 0;
  }
  return price;
}
export function chosenBeforeTheTest(
  first: number,
  item: { price?: PositiveOrZeroNumber },
): PositiveOrZeroNumber {
  const nothing: undefined = undefined;
  const price: PositiveOrZeroNumber | undefined = item.price;
  const other = first > 1 ? 1 : 2;
  if (price !== nothing) {
    return price;
  }
  return other;
}
