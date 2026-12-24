import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function teaPrice(prices: Record<string, number>): PositiveOrZeroNumber {
  const price = prices["tea"];
  if (price === undefined || !Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function teaPriceIsKnown(prices: Record<string, number | undefined>): PositiveOrZeroNumber {
  return prices["tea"] === undefined ? 0 : 1;
}

export function firstCell(cells: Uint8Array): PositiveOrZeroNumber {
  const cell = cells[0];
  if (cell === undefined || !Number.isFinite(cell) || cell < 0) {
    throw new RangeError("no cell");
  }
  return cell;
}

export function fourthLetter(text: string): NonEmptyString {
  const letter = text[3];
  if (letter === undefined || letter.length === 0) {
    throw new RangeError("text too short");
  }
  return letter;
}

export function firstByIndex(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const first = prices[0];
  if (first === undefined) {
    return 0;
  }
  return first;
}
