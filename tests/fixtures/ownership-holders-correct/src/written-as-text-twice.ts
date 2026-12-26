import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Shop {
  factor: number = 2;
  text(): string {
    const before = JSON.stringify(this);
    this.factor += 1;
    return before + JSON.stringify(this);
  }
  toJSON(): object {
    return { factor: this.factor };
  }
}
export function shop(): string {
  const one = new Shop();
  one.text();
  return one.text();
}
