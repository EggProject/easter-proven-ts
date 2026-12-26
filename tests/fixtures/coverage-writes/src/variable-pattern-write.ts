import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function shorthand(): PositiveOrZeroNumber {
  let price = -1;
  ({ price } = { price: 1 });
  return price;
}
export function shorthandOfAParameter(item: {
  readonly price: PositiveOrZeroNumber;
}): PositiveOrZeroNumber {
  let price: PositiveOrZeroNumber = 1;
  ({ price } = item);
  return price;
}
export function shorthandWrong(): PositiveOrZeroNumber {
  let price = 1;
  ({ price } = { price: -1 });
  return price;
}
export function conditionWrong(): PositiveOrZeroNumber {
  let price: PositiveOrZeroNumber = 1;
  ({ price } = { price: -1 });
  return price;
}
export function defaultWrong(): PositiveOrZeroNumber {
  let price = 1;
  [price = 2] = [-1];
  return price;
}
export function defaultOfAFieldWrong(): PositiveOrZeroNumber {
  let price = 1;
  ({ value: price = 2 } = { value: -1 });
  return price;
}
export function inALoopWrong(): PositiveOrZeroNumber {
  let price = 1;
  for (const value of [-1]) {
    [price] = [value];
  }
  return price;
}
export function inTryWrong(): PositiveOrZeroNumber {
  let price = 1;
  try {
    [price] = [-1];
    throw new Error("stop");
  } catch {
    return price;
  }
}
export function inAFunctionWrong(): PositiveOrZeroNumber {
  let price = 1;
  const change = (): void => {
    [price] = [-1];
  };
  change();
  return price;
}
export function inASwitchWrong(kind: string): PositiveOrZeroNumber {
  let price = 1;
  switch (kind) {
    case "a":
      [price] = [-1];
      break;
    default:
  }
  return price;
}
export function patternOfALoopWrong(): PositiveOrZeroNumber {
  let price = 1;
  for ([price] of [[-1]]) {
  }
  return price;
}
