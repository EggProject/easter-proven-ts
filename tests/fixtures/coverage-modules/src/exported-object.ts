import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const settings: { price: PositiveOrZeroNumber } = { price: 5 };

declare function load(name: string): { settings: { price: number } };

export function lower(): void {
  load("./exported-object").settings.price = -1;
}
export function priceWrong(): PositiveOrZeroNumber {
  return settings.price;
}
export function price(): PositiveOrZeroNumber {
  const current: number = settings.price;
  return current >= 0 && Number.isFinite(current) ? current : 0;
}
