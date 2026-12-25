import type { PositiveNumber } from "@easter-proven-ts/types";

// The function before each wrong one resolves the other type of the pair first.
export interface Item {
  readonly parent: Parent | undefined;
  readonly amount: PositiveNumber;
}
export type Parent = Item;
export function itemRight(): Item {
  return { parent: undefined, amount: 1 };
}
export function aliasWrong(amount: number): Parent {
  return { parent: undefined, amount };
}

export interface Entry {
  readonly children: Group | undefined;
  readonly amount: PositiveNumber;
}
export interface Group extends Entry {
  readonly title: string;
}
export function entryRight(): Entry {
  return { children: undefined, amount: 1 };
}
export function extendingWrong(amount: number): Group {
  return { children: undefined, amount, title: "all" };
}

export interface First {
  readonly second: Second | undefined;
  readonly amount: PositiveNumber;
}
export interface Second {
  readonly first: First;
}
export function firstRight(given: Second | undefined): First {
  return { second: given, amount: 1 };
}
export function fieldWrong(amount: number): Second {
  return { first: { second: undefined, amount } };
}
