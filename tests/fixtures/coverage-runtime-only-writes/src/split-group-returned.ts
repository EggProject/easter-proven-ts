import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function cut(text: string): string[] {
  return text.split(/(a)?,/u);
}

export function price(text: string): PositiveOrZeroNumber {
  const parts = cut(text);
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
