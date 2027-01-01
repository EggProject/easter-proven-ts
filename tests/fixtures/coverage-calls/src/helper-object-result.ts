import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  readonly price: number;
}
interface Offer {
  readonly discount?: number;
}
function tea(): Priced {
  return { price: 2 };
}
function offer(): Offer {
  return {};
}
function pair(): readonly number[] {
  return [1, 2];
}
export function ofAField(): PositiveOrZeroNumber {
  return tea().price;
}
export function ofAnAbsentField(): PositiveOrZeroNumber {
  return offer().discount === undefined ? 1 : -1;
}
export function ofAnElement(): PositiveOrZeroNumber {
  const first = pair()[0];
  return first === undefined ? 0 : first;
}
export function ofTheLength(): PositiveOrZeroNumber {
  return pair().length === 2 ? 1 : -1;
}
