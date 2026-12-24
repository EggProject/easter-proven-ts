import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function equalsItsEscape(): number {
  const character: string = "\u{30000}";
  const price: PositiveOrZeroNumber = character === "\\u{30000}" ? 1 : -1;
  return price;
}

export function differsFromItsEscape(): number {
  const character: string = "\u{30000}";
  const price: PositiveOrZeroNumber = character === "\\u{30000}" ? -1 : 1;
  return price;
}

export function lengthNine(): number {
  const character: string = "\u{30000}";
  const price: PositiveOrZeroNumber = character.length === 9 ? 1 : -1;
  return price;
}

export function lengthTwo(): number {
  const character: string = "\u{30000}";
  const price: PositiveOrZeroNumber = character.length === 2 ? 1 : -1;
  return price;
}
