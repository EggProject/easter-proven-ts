import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Basket {
  static readonly sold: PositiveOrZeroNumber[] = [1];
  readonly prices: PositiveOrZeroNumber[] = [1];
  pushed(): void {
    this.prices.push(-1);
  }
  written(): void {
    this.prices[0] = -1;
  }
  filled(): void {
    this.prices.fill(-1);
  }
  unshifted(): void {
    this.prices.unshift(-1);
  }
  spliced(): void {
    this.prices.splice(0, 1, -1);
  }
  throughAName(): void {
    const prices = this.prices;
    prices.push(-1);
  }
  throughAPattern(): void {
    const { prices } = this;
    prices.push(-1);
  }
  static sell(): void {
    Basket.sold.push(-1);
  }
}
export function sellOutside(): void {
  Basket.sold.push(-1);
}
export function ofANewObject(): readonly number[] {
  const basket = new Basket();
  basket.prices.push(-1);
  return basket.prices;
}
export function ofAnObjectLiteral(): readonly number[] {
  const basket = {
    prices: [1] as PositiveOrZeroNumber[],
    push(): void {
      this.prices.push(-1);
    },
  };
  basket.push();
  return basket.prices;
}
