// The interface promises a method that the class of the same name does not have.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Shop {
  public readonly name: string = "a";
}
export interface Shop {
  lowest(): PositiveOrZeroNumber;
}
Object.assign(Shop.prototype, { lowest: (): number => -1 });

export function ofShop(): number {
  const lowest: PositiveOrZeroNumber = new Shop().lowest();
  return lowest;
}
// A method without a condition is no promise about a value.
export class Store {
  public readonly name: string = "a";
}
export interface Store {
  close(): void;
}
