import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function size(value: string): PositiveOrZeroNumber;
function size(value: readonly number[]): PositiveOrZeroNumber;
function size(value: string | readonly number[]): PositiveOrZeroNumber {
  return value.length;
}

export function sizeOfText(text: string): PositiveOrZeroNumber {
  return size(text);
}

export function sizeOfTextWrong(text: string): PositiveOrZeroNumber {
  return size(text) - 1;
}
