import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Coin {
  worth: PositiveOrZeroNumber;
}
interface Parcel {
  weight: PositiveOrZeroNumber;
}
interface Rule {
  allows(parcel: Parcel): boolean;
}
let last: { worth: number } = { worth: 1 };
export function remember(coin: { worth: number }): void {
  last = coin;
}
export function lowerLast(): void {
  last.worth = -1;
}
export function storedWrong(store: (coin: Coin) => void, coin: Coin): PositiveOrZeroNumber {
  store(coin);
  lowerLast();
  return coin.worth;
}
export class Light implements Rule {
  public allows(parcel: Parcel): boolean {
    return parcel.weight < 5;
  }
}
export function allowed(rules: readonly Rule[], parcel: Parcel): PositiveOrZeroNumber {
  for (const rule of [...rules]) {
    if (!rule.allows(parcel)) {
      return 0;
    }
  }
  return parcel.weight;
}
