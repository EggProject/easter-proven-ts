import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function ofTextWrong(item: Item, text: string): void {
  if (text[3] === undefined) {
    item.price = -1;
  }
}
export function ofText(text: string): PositiveOrZeroNumber {
  return text[3] === undefined ? 1 : 2;
}
export function ofAnOptionalParameterWrong(item: Item, prices?: readonly number[]): void {
  if (prices !== undefined && prices[5] === undefined) {
    item.price = -1;
  }
}
export function ofAnOptionalParameter(prices?: readonly number[]): PositiveOrZeroNumber {
  if (prices !== undefined && prices.length === 0) {
    return prices[0] === undefined ? 1 : -1;
  }
  return 0;
}
