import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Shop {
  lowest(): PositiveOrZeroNumber;
}
const hidden: any = { lowest: (): number => -1 };

export const shop: Shop = hidden;
export function parsed(text: string): Shop {
  return JSON.parse(text);
}
export function weaker(source: { lowest: () => number }): Shop {
  return source;
}
export function same(source: { lowest: () => PositiveOrZeroNumber }): Shop {
  return source;
}
