import type { NonNegative } from "@easter-proven-ts/types";

function size(value: string): NonNegative;
function size(value: readonly number[]): NonNegative;
function size(value: string | readonly number[]): NonNegative {
  return value.length;
}

export function sizeOfText(text: string): NonNegative {
  return size(text);
}
