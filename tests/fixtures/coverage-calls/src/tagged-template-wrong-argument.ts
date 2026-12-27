import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function tag(parts: TemplateStringsArray, price: PositiveOrZeroNumber): number {
  return parts.length + price;
}
export function tagged(): number {
  return tag`price ${-1}`;
}
