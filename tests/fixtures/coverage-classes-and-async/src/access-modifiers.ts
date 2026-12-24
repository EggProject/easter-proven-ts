import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  private readonly price: PositiveOrZeroNumber = 1;
  protected readonly fee: PositiveOrZeroNumber = 1;
  public readonly tax: PositiveOrZeroNumber = 1;
  total(): number {
    return this.price + this.fee + this.tax;
  }
}
export class ItemWrong {
  private readonly price: PositiveOrZeroNumber = -1;
  protected readonly fee: PositiveOrZeroNumber = -1;
  public readonly tax: PositiveOrZeroNumber = -1;
  total(): number {
    return this.price + this.fee + this.tax;
  }
}
