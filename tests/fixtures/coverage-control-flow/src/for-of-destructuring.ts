import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
  readonly note: number;
}
export function last(items: readonly Item[]): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  for (const { price } of items) {
    found = price;
  }
  return found;
}
export function lastNoteWrong(items: readonly Item[]): PositiveOrZeroNumber {
  let found = 0;
  for (const { note } of items) {
    found = note;
  }
  return found;
}
export function assigned(lines: readonly Item[]): PositiveOrZeroNumber {
  let price = 0;
  for ({ price } of lines) { }
  return price;
}
export function assignedWrong(lines: readonly Item[]): PositiveOrZeroNumber {
  let note = 0;
  for ({ note } of lines) { }
  return note;
}
