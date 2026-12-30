import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
export function ofAGenericArray<Prices extends PositiveOrZeroNumber[]>(prices: Prices): void {
  prices.push(1);
}

export function ofAGenericArrayWrong<Prices extends PositiveOrZeroNumber[]>(prices: Prices): void {
  prices.push(-1);
}
export function ofAGenericObject<Priced extends Basket>(basket: Priced): void {
  basket.prices.push(1);
}

export function ofAGenericObjectWrong<Priced extends Basket>(basket: Priced): void {
  basket.prices.push(-1);
}
