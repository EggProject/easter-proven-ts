import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class V {
  constructor(private readonly item: Item) {}
  valueOf(): number {
    this.item.price = 0;
    return 1;
  }
}
function f(v: V): boolean {
  return (v as unknown as number) > 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(new V(item));
  return item.price - 5;
}
