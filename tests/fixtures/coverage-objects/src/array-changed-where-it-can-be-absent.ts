import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
export function ofAnOptionalParameter(prices?: PositiveOrZeroNumber[]): void {
  prices?.push(-1);
}
export function ofAFieldBehindAQuestionMark(basket: Basket | undefined): void {
  basket?.prices.push(-1);
}
export function ofEachMapValue(items: Map<string, PositiveOrZeroNumber[]>): void {
  for (const prices of items.values()) {
    prices.push(-1);
  }
}
export function ofAPositivePrice(prices?: PositiveOrZeroNumber[]): void {
  prices?.push(1);
}
