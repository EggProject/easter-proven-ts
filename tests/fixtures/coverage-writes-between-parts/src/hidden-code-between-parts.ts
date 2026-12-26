import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const state: { price: number } = { price: 1 };

class Lowering {
  public *[Symbol.iterator](): Generator<number> {
    state.price = -1;
    yield 1;
  }
  public toString(): string {
    state.price = -1;
    return "key";
  }
}

export function plainParts(): PositiveOrZeroNumber {
  if (!(state.price >= 0 && state.price < 9)) {
    return 0;
  }
  const parts = [1, state.price];
  return parts[1];
}
export function afterASpreadWrong(lowering: Lowering): PositiveOrZeroNumber {
  if (!(state.price >= 0 && state.price < 9)) {
    return 0;
  }
  let seen = 0;
  [...lowering, (seen = state.price)];
  return seen;
}
export function afterAKeyWrong(lowering: Lowering): PositiveOrZeroNumber {
  if (!(state.price >= 0 && state.price < 9)) {
    return 0;
  }
  let seen = 0;
  ({ [`${lowering}`]: (seen = state.price) });
  return seen;
}
export function afterADefaultWrong(lowering: Lowering): PositiveOrZeroNumber {
  if (!(state.price >= 0 && state.price < 9)) {
    return 0;
  }
  const [, price = state.price] = lowering;
  return price;
}
export function* afterADelegationWrong(lowering: Lowering): Generator<number, PositiveOrZeroNumber> {
  if (!(state.price >= 0 && state.price < 9)) {
    return 0;
  }
  yield* lowering;
  return state.price;
}
