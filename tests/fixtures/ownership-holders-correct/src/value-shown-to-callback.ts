import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Money {
  readonly amount: number;
  constructor(amount: number) {
    this.amount = amount;
  }
  isFree(): boolean {
    return this.amount === 0;
  }
}
function shown(price: Money, show: (price: Money) => void): boolean {
  show(price);
  return price.isFree();
}
export function free(): boolean {
  let calls = 0;
  const free = shown(new Money(0), (price: Money): void => {
    calls += price.amount;
  });
  return free && calls === 0;
}
