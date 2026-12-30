import type { NonEmptyString } from "@easter-proven-ts/types";

export function labelled(): `item-${NonEmptyString}` {
  return "item-tea";
}

export function shouted(name: Uppercase<NonEmptyString>): string {
  return name;
}
