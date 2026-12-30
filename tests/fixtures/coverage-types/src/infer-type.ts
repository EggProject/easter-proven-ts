import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type ElementOf<List> = List extends readonly (infer Element)[] ? Element : never;
export function price(): ElementOf<readonly PositiveOrZeroNumber[]> {
  return 1;
}

export function priceWrong(): ElementOf<readonly PositiveOrZeroNumber[]> {
  return -1;
}

interface Wrapper<Inside> {
  inside: Inside;
}

type Unwrapped<Type> = Type extends Wrapper<infer Inside> ? Inside : never;

export function unwrapped(): Unwrapped<Wrapper<PositiveOrZeroNumber>> {
  return 1;
}

export function unwrappedWrong(): Unwrapped<Wrapper<PositiveOrZeroNumber>> {
  return -1;
}
