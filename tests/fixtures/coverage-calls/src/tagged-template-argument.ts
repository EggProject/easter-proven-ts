import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function tag(_parts: TemplateStringsArray, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price;
}
export function tagged(): PositiveOrZeroNumber {
  return tag`price ${1}`;
}
export function taggedWrong(): PositiveOrZeroNumber {
  return tag`price ${-1}`;
}
