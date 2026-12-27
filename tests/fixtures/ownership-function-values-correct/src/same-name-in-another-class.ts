import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Priced {
  price: PositiveOrZeroNumber;
}
export class Basket {
  private readonly items: Priced[] = [];
  add(item: Priced): void {
    this.items.push(item);
  }
}
export class Sum {
  private total: number = 0;
  add(item: Priced): void {
    this.total += item.price;
  }
}
export function added(sum: Sum, item: Priced): PositiveOrZeroNumber {
  sum.add(item);
  return item.price;
}
