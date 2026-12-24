import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function parsed(text: string): PositiveOrZeroNumber {
  const value = parseFloat(text);
  return Number.isFinite(value) && value >= 0 ? value : 0;
}
export function parsedWrong(text: string): PositiveOrZeroNumber {
  return parseInt(text, 10) + Number.parseFloat(text);
}
