import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const kept: PositiveOrZeroNumber[] = [1];
const store: { readonly prices: PositiveOrZeroNumber[] } = { prices: [1] };

export function changed(price: PositiveOrZeroNumber): void {
  kept.push(price);
  kept.fill(price);
  store.prices.push(price);
}

export function pushedWrong(): void {
  kept.push(-1);
}

export function filledWrong(): void {
  kept.fill(-1);
}

export function pushedToAFieldWrong(): void {
  store.prices.push(-1);
}
