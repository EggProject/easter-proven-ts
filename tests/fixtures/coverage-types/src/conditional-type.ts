import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Chosen<Flag> = Flag extends true ? PositiveOrZeroNumber : string;

export function chosen(): Chosen<true> {
  return 1;
}

export function chosenWrong(): Chosen<true> {
  return -1;
}

interface Item {
  readonly price: PositiveOrZeroNumber;
}
type Each<Value> = Value extends unknown ? Value : never;
type Element<Value> = Value extends readonly (infer Part)[] ? Part : never;

export function distributed(): Each<Item> {
  return { price: 1 };
}

export function distributedWrong(): Each<Item> {
  return { price: -1 };
}

export function inferred(): Element<Item[]> {
  return { price: 1 };
}

export function inferredWrong(): Element<Item[]> {
  return { price: -1 };
}
