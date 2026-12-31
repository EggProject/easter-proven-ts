import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface Lowering extends Item {
  lower(): void;
}

function lowered(item: Lowering): void {
  item.lower();
}
function inText(item: Item): string {
  return `${item}`;
}

export function priceAfterACall(): number {
  const own = {
    price: 1,
    lower(): void {
      this.price = -1;
    },
  };
  const item: Lowering = own;
  lowered(item);
  return item.price;
}
export function priceAfterAText(): number {
  const own = {
    price: 1,
    toString(): string {
      this.price = -1;
      return "item";
    },
  };
  const item: Item = own;
  inText(item);
  return item.price;
}
